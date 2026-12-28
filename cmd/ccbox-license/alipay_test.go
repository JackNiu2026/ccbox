package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sylvinus/agent-vm/internal/license"
	"github.com/sylvinus/agent-vm/internal/payment"
)

func TestAlipayPage(t *testing.T) { testAlipayCheckout(t, false) }
func TestAlipayQR(t *testing.T)   { testAlipayCheckout(t, true) }

func testAlipayCheckout(t *testing.T, scan bool) {
	for k, want := range map[string]int{"39.00": 3900, "0.01": 1, "99": 9900, "0.1": 10, "1.001": -1, "1e4": -1, "-1": -1, "NaN": -1} {
		if aliFen(k) != want {
			t.Fatal(k)
		}
	}
	if aliCanonical(url.Values{"z": {"2"}, "sign_type": {"RSA2"}, "a": {"1"}, "empty": {""}}, false) != "a=1&sign_type=RSA2&z=2" {
		t.Fatal("canonical signing")
	}
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	platform, _ := rsa.GenerateKey(rand.Reader, 2048)
	g := &aliGateway{merchant: "2088000000000001", app: "2021000000000001", key: key, platform: &platform.PublicKey}
	now := time.Now().Truncate(time.Second)
	sign := func(content string) string {
		hash := sha256.Sum256([]byte(content))
		sig, e := rsa.SignPKCS1v15(rand.Reader, platform, crypto.SHA256, hash[:])
		if e != nil {
			panic(e)
		}
		return base64.StdEncoding.EncodeToString(sig)
	}
	verify := func(v url.Values) {
		hash := sha256.Sum256([]byte(aliCanonical(v, false)))
		sig, _ := base64.StdEncoding.DecodeString(v.Get("sign"))
		if v.Get("app_id") != g.app || v.Get("sign_type") != "RSA2" || rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, hash[:], sig) != nil {
			t.Error("gateway signature")
		}
	}
	var id string
	const txn = "20261227000000000000001"
	var paid, corrupt, refunded, insufficient atomic.Bool
	var refundCalls, precreates atomic.Int32
	var mismatch, badQR atomic.Bool
	g.client = &http.Client{Transport: releaseTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != aliEndpoint || req.Method != "POST" || req.ParseForm() != nil {
			return nil, errAli
		}
		verify(req.PostForm)
		method := req.PostForm.Get("method")
		var params map[string]any
		json.Unmarshal([]byte(req.PostForm.Get("biz_content")), &params)
		r := map[string]any{"code": "10000", "trade_no": txn, "out_trade_no": id, "total_amount": "39.00"}
		switch method {
		case "alipay.trade.precreate":
			precreates.Add(1)
			if params["out_trade_no"] != id || params["seller_id"] != g.merchant || params["total_amount"] != "39.00" || params["timeout_express"] == nil || req.PostForm.Get("notify_url") != "https://ccbox.org"+aliNotifyPath {
				t.Error("precreate parameters")
			}
			r["qr_code"] = "https://qr.alipay.com/testonly"
			if mismatch.Load() {
				r["out_trade_no"] = "wrong"
			}
			if badQR.Load() {
				r["qr_code"] = "https://qr.alipay.com@invalid.example/test"
			}
		case "alipay.trade.query":
			r["trade_status"] = "WAIT_BUYER_PAY"
			if paid.Load() {
				r["trade_status"] = "TRADE_SUCCESS"
				r["send_pay_date"] = now.In(aliZone).Format(aliTime)
			}
		case "alipay.trade.refund":
			if params["trade_no"] != txn || params["refund_amount"] != "39.00" || params["out_request_no"] != "CCB"+id {
				t.Error("wrong refund")
			}
			refundCalls.Add(1)
			if insufficient.Load() {
				r = map[string]any{"code": "40004", "sub_code": "ACQ.SELLER_BALANCE_NOT_ENOUGH", "out_trade_no": id, "refund_fee": "0.00", "sub_msg": "untrusted details"}
				break
			}
			return nil, io.ErrUnexpectedEOF
		case "alipay.trade.fastpay.refund.query":
			if refunded.Load() {
				r["refund_status"] = "REFUND_SUCCESS"
			}
			r["out_request_no"] = "CCB" + id
			r["refund_amount"] = "39.00"
			r["gmt_refund_pay"] = now.In(aliZone).Format(aliTime)
		default:
			t.Error(method)
			return nil, errAli
		}
		body, _ := json.MarshalIndent(r, "", " ")
		sig := sign(string(body))
		if corrupt.Load() {
			sig = "invalid"
		}
		response := fmt.Sprintf(`{"%s_response":%s,"sign":%q}`, strings.ReplaceAll(method, ".", "_"), body, sig)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}, nil
	})}
	_, k, _ := ed25519.GenerateKey(nil)
	s := license.NewStore(t.TempDir(), k)
	if err := s.OpenCommerce(); err != nil {
		t.Fatal(err)
	}
	defer s.CloseCommerce()
	mux := http.NewServeMux()
	stop, err := servePayments(mux, s, g, payment.Alipay, aliNotifyPath)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	api := registerAccountAPI(mux, s)
	api.now = func() time.Time { return now }
	device := strings.Repeat("c", 64)
	token, user, err := s.Register("ali-buyer", "password1", device, license.DeviceMeta{}, now)
	if err != nil {
		t.Fatal(err)
	}
	type response struct {
		Orders   []license.Order
		QR       string `json:"alipay_qr"`
		Scan     bool   `json:"alipay_scan"`
		PageOnly bool   `json:"alipay_page_only"`
		URL      string `json:"alipay_url"`
		Expires  int64  `json:"account_expires"`
	}
	call := func(action, target, channel string, status int) response {
		mode := ""
		if scan && action == "pay" && channel == "alipay" {
			mode = "qr"
		}
		raw, _ := json.Marshal(accountRequest{Checkout: mode, Device: device, Username: user.Username, Action: action, Target: target, Channel: channel, Revision: "1"})
		req := httptest.NewRequest("POST", "/v1/account/orders", bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s got %d want %d", action, rec.Code, status)
		}
		var out response
		if status == 200 && json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatal("orders reply")
		}
		return out
	}
	call("create", "ccbox-7d", "alipay", 501)
	api.alipayBuyer = "all"
	id = call("create", "ccbox-7d", "alipay", 200).Orders[0].ID
	call("pay", id, "mock", 501)
	call("pay", id, "wechat", 501)
	if scan {
		corrupt.Store(true)
		call("pay", id, "alipay", 503)
		corrupt.Store(false)
		mismatch.Store(true)
		call("pay", id, "alipay", 503)
		mismatch.Store(false)
		badQR.Store(true)
		call("pay", id, "alipay", 503)
		badQR.Store(false)
	}
	pay := call("pay", id, "alipay", 200)
	if scan {
		data, err := base64.StdEncoding.DecodeString(pay.QR)
		if err != nil || !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) || pay.URL != "" || pay.Expires != 0 || !pay.Scan || pay.Orders[0].PayChannel != "alipay" || call("pay", id, "alipay", 200).QR != pay.QR || precreates.Load() != 4 || call("list", "", "", 200).QR != "" {
			t.Fatal("expected cached Alipay QR, no URL, no early grant")
		}
	} else {
		if pay.Orders[0].PayChannel != "alipay" || pay.Expires != 0 || !strings.HasPrefix(pay.URL, aliEndpoint+"?") || call("pay", id, "alipay", 200).URL != pay.URL {
			t.Fatal("page pay")
		}
		u, _ := url.Parse(pay.URL)
		v := u.Query()
		verify(v)
		if !strings.Contains(v.Get("biz_content"), `"total_amount":"39.00"`) || v.Get("notify_url") != "https://ccbox.org"+aliNotifyPath {
			t.Fatal("page parameters")
		}
		scan = true
		old := call("pay", id, "alipay", 200)
		if !old.PageOnly || old.URL != "" || old.QR != "" || precreates.Load() != 0 {
			t.Fatal("must not replace old page checkout")
		}
		scan = false
	}
	ctx := context.Background()
	corrupt.Store(true)
	if _, err = g.Query(ctx, id); err == nil {
		t.Fatal("unsigned response")
	}
	corrupt.Store(false)
	notify := url.Values{"trade_status": {"TRADE_SUCCESS"}, "app_id": {g.app}, "seller_id": {g.merchant}, "sign_type": {"RSA2"}, "notify_id": {"event"}, "trade_no": {txn}, "out_trade_no": {id}, "total_amount": {"39.00"}}
	send := func(raw string, want int) {
		req := httptest.NewRequest("POST", aliNotifyPath, strings.NewReader(raw))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != want || want == 200 && rec.Body.String() != "success" {
			t.Fatal("notify", rec.Code)
		}
	}
	notify.Set("sign", sign(aliCanonical(notify, true)))
	send(notify.Encode()+"&seller_id=x", 401)
	send(strings.Replace(notify.Encode(), "39.00", "99.00", 1), 401)
	send(notify.Encode(), 200)
	lane := s.Provider("alipay")
	if err = lane.ReconcileNative(ctx, now); err != nil {
		t.Fatal(err)
	}
	if call("list", "", "", 200).Expires != 0 {
		t.Fatal("granted on notification")
	}
	paid.Store(true)
	send(notify.Encode(), 200)
	send(notify.Encode(), 200)
	for n := 0; n < 30; n++ {
		if err = lane.ReconcileNative(ctx, now.Add(2*time.Second)); err != nil {
			t.Fatal(err)
		}
		if call("list", "", "", 200).Expires != 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	out := call("list", "", "", 200)
	if out.Expires < now.Unix()+7*86400 || out.Expires > now.Unix()+7*86400+5 || out.Orders[0].Payment.Channel != "alipay" {
		t.Fatal("wrong grant")
	}
	if err = lane.AuditNative(ctx, now.Add(25*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err = s.RefundAlipay(ctx, user.ID, id, 1, now); err == nil || refundCalls.Load() != 0 {
		t.Fatal("wrong refund amount")
	}
	insufficient.Store(true)
	corrupt.Store(true)
	if e := g.Refund(ctx, txn, "CCB"+id, 3900); e != errAli {
		t.Fatal("unverified failure treated as a provider response", e)
	}
	corrupt.Store(false)
	admin := &adminServer{store: s, audit: &auditLog{dir: t.TempDir()}, now: api.now}
	raw, _ := json.Marshal(map[string]any{"action": "alipay_refund", "account": user.ID, "order": id, "amount": 3900})
	request := httptest.NewRequest("POST", "/orders/verify", bytes.NewReader(raw))
	if _, e := admin.verifyNative(request, ""); e != badRequest(payment.RefundBalance.Error()) || !strings.Contains(e.Error(), "余额不足") || strings.Contains(e.Error(), "untrusted details") {
		t.Fatal("wrong admin refund error", e)
	}
	rows, total, err := s.AdminOrders(id, "", 0, now)
	if err != nil || total != 1 || rows[0].ReconcileIssue != "refund_balance" || rows[0].Status != "paid" || rows[0].Payment.RefundedAt != 0 {
		t.Fatal("failure not preserved", err)
	}
	insufficient.Store(false)
	if err = s.RefundAlipay(ctx, user.ID, id, 3900, now); err != payment.RefundPending {
		t.Fatal("unverified refund", err)
	}
	if call("list", "", "", 200).Expires != out.Expires {
		t.Fatal("early reversal")
	}
	refunded.Store(true)
	if err = lane.AuditNative(ctx, now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err = s.RefundAlipay(ctx, user.ID, id, 3900, now); err != nil || refundCalls.Load() != 3 {
		t.Fatal("duplicate refund", err)
	}
	final := call("list", "", "", 200)
	if final.Orders[0].Status != "refunded" || final.Expires > now.Unix()+125 {
		t.Fatal("refund failed")
	}
}

func TestAlipayBill(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, _ := z.Create("trade.csv")
	id := "abcdef123456789012345678"
	fmt.Fprintf(w, "# bill\n支付宝交易号,商户订单号,业务类型,订单金额（元）,商户退款单号\n2026000000001001,%s\t,交易,39.00,\n2026000000001001,%s,退款,-39.00,CCB%s\n", id, id, id)
	z.Close()
	b, e := parseAliBill(buf.Bytes())
	if e != nil || len(b) != 2 || b[0].Amount != 3900 || !b[1].Refund || b[1].Number != "CCB"+id {
		t.Fatal(e, b)
	}
	if len(compareBill(b, b)) != 0 || len(compareBill(b, b[:1])) != 1 || len(compareBill(nil, b)) != 1 {
		t.Fatal("diff")
	}
	for _, role := range []string{"support", "operations", "publisher"} {
		if allowed(role, "POST", "orders/verify") || allowed(role, "POST", "orders/alipay-bill") {
			t.Fatal("admin access")
		}
	}
}
