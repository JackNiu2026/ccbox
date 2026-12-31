package main

import (
	"bytes"
	"context"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sylvinus/agent-vm/internal/host"
	"github.com/sylvinus/agent-vm/internal/license"
)

func TestWeChatCheckoutCode(t *testing.T) {
	const base = "weixin://wxpay/bizpayurl?"
	if !validWeChatQR(base+"pr=Fixture") || !validWeChatQR(base+"v=1&pr=Fixture") {
		t.Fatal("valid Native code refused")
	}
	for _, bad := range []string{base + "pr=", base + "pr=x&pr=y", base + "pr=x#extra", base + "pr=%zz", "https://wxpay/bizpayurl?pr=x", "weixin://other@wxpay/bizpayurl?pr=x"} {
		if validWeChatQR(bad) {
			t.Fatal("unexpected code accepted")
		}
	}
}

func TestNativeOffByDefault(t *testing.T) {
	t.Setenv("CCBOX_WECHAT_ENABLED", "")
	if g, err := wxFromEnv(); err != nil || g != nil {
		t.Fatal("unexpected real payment provider")
	}
	t.Setenv("CCBOX_WECHAT_ENABLED", "1")
	t.Setenv("CCBOX_WECHAT_BUYER", "all")
	t.Setenv("CCBOX_WECHAT_NOTIFY_URL", "http://localhost/v1/payments/wechat/notify")
	if g, err := wxFromEnv(); err == nil || g != nil {
		t.Fatal("insecure configuration accepted")
	}
}

// A local transport signs its responses with a disposable platform key.
// No environment credentials or network connections are used.
func TestNativeSignedCheckout(t *testing.T) {
	merchant, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	platform, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	secret := make([]byte, 32)
	rand.Read(secret)
	const kid = "PUB_KEY_ID_10000000000000000000000000000001"
	const app = "wx0123456789abcdef"
	const mch = "1000000001"
	now := time.Now().Truncate(time.Second)
	signed := func(body string) http.Header {
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		msg := sha256.Sum256([]byte(ts + "\nrandom-nonce\n" + body + "\n"))
		sig, err := rsa.SignPKCS1v15(rand.Reader, platform, crypto.SHA256, msg[:])
		if err != nil {
			panic(err)
		}
		h := http.Header{}
		h.Set("Request-ID", "fixture")
		h.Set("Wechatpay-Serial", kid)
		h.Set("Wechatpay-Nonce", "random-nonce")
		h.Set("Wechatpay-Timestamp", ts)
		h.Set("Wechatpay-Signature", base64.StdEncoding.EncodeToString(sig))
		h.Set("Content-Type", "application/json")
		return h
	}
	var id string
	transaction := func() string {
		return fmt.Sprintf(`{"mchid":%q,"appid":%q,"out_trade_no":%q,"transaction_id":"420000000000000001","trade_type":"NATIVE","trade_state":"SUCCESS","success_time":%q,"amount":{"total":3900,"currency":"CNY"}}`, mch, app, id, now.Format(time.RFC3339))
	}
	var corrupt, paid, deny, emptyClosed atomic.Bool
	transport := releaseTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.mch.weixin.qq.com" || !strings.Contains(r.Header.Get("Authorization"), "WECHATPAY2-SHA256-RSA2048") {
			return nil, fmt.Errorf("unexpected request")
		}
		body := transaction()
		status := 200
		if r.Method == "POST" && r.URL.Path == "/v3/pay/transactions/native" {
			var in struct {
				AppID  string `json:"appid"`
				MchID  string `json:"mchid"`
				Expiry string `json:"time_expire"`
				Order  string `json:"out_trade_no"`
				Amount struct {
					Total    int
					Currency string
				}
				Notify string `json:"notify_url"`
			}
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Order != id || in.Amount.Total != 3900 || in.Amount.Currency != "CNY" ||
				in.AppID != app || in.MchID != mch || in.Notify != "https://merchant.invalid"+nativeNotifyPath {
				t.Error("bad order snapshot")
			}
			if expiry, err := time.Parse(time.RFC3339, in.Expiry); err != nil || !expiry.After(now) {
				t.Error("bad expiry")
			}
			body = `{"code_url":"weixin://wxpay/bizpayurl?pr=Fixture"}`
			if deny.Load() {
				status, body = 403, `{"code":"NO_AUTH","message":"merchant details must remain private"}`
			}
		} else if r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/close") {
			status = 204
			body = ""
		} else if r.Method == "GET" && r.URL.Path == "/v3/refund/domestic/refunds/test_refund" {
			body = fmt.Sprintf(`{"refund_id":"wx_refund","out_refund_no":"test_refund","out_trade_no":%q,"transaction_id":"420000000000000001","status":"SUCCESS","success_time":%q,"amount":{"refund":3900,"total":3900,"currency":"CNY"}}`, id, now.Format(time.RFC3339))
		} else if r.Method != "GET" || !strings.HasSuffix(r.URL.Path, "/"+id) || r.URL.Query().Get("mchid") != mch {
			t.Error("unexpected transaction")
			return nil, errWXResponse
		} else if emptyClosed.Load() {
			body = fmt.Sprintf(`{"mchid":%q,"appid":"","out_trade_no":%q,"trade_state":"CLOSED"}`, mch, id)
		} else if !paid.Load() {
			body = strings.Replace(body, "SUCCESS", "NOTPAY", 1)
		}
		h := signed(body)
		if corrupt.Load() {
			h.Set("Wechatpay-Signature", "invalid")
		}
		return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
	g, err := newWXGateway(mch, app, "https://merchant.invalid"+nativeNotifyPath, "123456", kid, string(secret), merchant, &platform.PublicKey, transport)
	if err != nil {
		t.Fatal(err)
	}
	_, key, _ := ed25519.GenerateKey(nil)
	s := license.NewStore(t.TempDir(), key)
	if err = s.OpenCommerce(); err != nil {
		t.Fatal(err)
	}
	defer s.CloseCommerce()
	mux := http.NewServeMux()
	stop, err := serveNative(mux, s, g)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	api := registerAccountAPI(mux, s)
	api.now = func() time.Time { return now }
	device := strings.Repeat("c", 64)
	token, u, err := s.Register("wx-buyer", "password1", device, license.DeviceMeta{}, now)
	if err != nil {
		t.Fatal(err)
	}
	type response struct {
		Code    string          `json:"code"`
		Error   string          `json:"error"`
		Orders  []license.Order `json:"orders"`
		QR      string          `json:"wechat_qr"`
		Enabled bool            `json:"wechat_payments"`
		Expires int64           `json:"account_expires"`
	}
	call := func(action, target, channel string, status int) response {
		raw, _ := json.Marshal(accountRequest{Device: device, Username: u.Username, Action: action, Target: target, Channel: channel, Revision: "1"})
		req := httptest.NewRequest("POST", "/v1/account/orders", bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s: %d %.150s", action, rec.Code, rec.Body.String())
		}
		var out response
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	api.wechatBuyer = strings.Repeat("f", 32)
	if call("list", "", "", 200).Enabled {
		t.Fatal("unauthorized account shown checkout")
	}
	call("create", "ccbox-7d", "wechat", 501)
	api.wechatBuyer = u.ID
	call("create", "ccbox-7d", "", 501)
	orders := call("create", "ccbox-7d", "wechat", 200)
	id = orders.Orders[0].ID
	api.wechatBuyer = "paused"
	call("pay", id, "wechat", 501)
	api.wechatBuyer = u.ID
	call("pay", id, "mock", 501)
	deny.Store(true)
	denied := call("pay", id, "wechat", 422)
	if denied.Code != "wechat_unavailable" || !strings.Contains(denied.Error, "微信支付暂不可用") || strings.Contains(denied.Error, "merchant") || denied.QR != "" {
		t.Fatal("unsafe prepay rejection", denied)
	}
	if o := call("list", "", "", 200).Orders[0]; o.PayChannel != "" || o.Status != "pending" || o.NativeStarted {
		t.Fatal("verified first refusal locked the order")
	}
	if call("list", "", "", 200).Enabled {
		t.Fatal("verified NO_AUTH still offered to new buyers")
	}
	deny.Store(false)
	call("pay", id, "wechat", 422) // no second gateway call while cooling down
	api.now = func() time.Time { return now.Add(6 * time.Minute) }
	if !call("list", "", "", 200).Enabled {
		t.Fatal("WeChat did not recover after cooldown")
	}
	api.now = func() time.Time { return now }
	api.wechatDeniedUntil.Store(0)
	deny.Store(true)
	corrupt.Store(true)
	call("pay", id, "wechat", 503)
	if !call("list", "", "", 200).Enabled {
		t.Fatal("unverified refusal globally disabled the channel")
	}
	corrupt.Store(false)
	call("pay", id, "wechat", 503)
	if o := call("list", "", "", 200).Orders[0]; o.PayChannel != "wechat" || !o.NativeStarted {
		t.Fatal("unknown initial result must keep the channel locked")
	}
	emptyClosed.Store(true)
	if o := call("cancel", id, "", 200).Orders[0]; o.Status != "cancelled" || o.Payment != nil {
		t.Fatal("verified empty closure without an issued QR", o.Status)
	}
	emptyClosed.Store(false)
	deny.Store(false)
	id = call("create", "ccbox-7d", "wechat", 200).Orders[0].ID
	pay := call("pay", id, "wechat", 200)
	if !pay.Enabled || !strings.HasPrefix(pay.QR, "iVBOR") || pay.Expires != 0 {
		t.Fatal("missing QR or premature grant")
	}
	api.wechatDeniedUntil.Store(now.Add(5 * time.Minute).Unix())
	if repeat := call("pay", id, "wechat", 200); repeat.QR != pay.QR || !repeat.Enabled {
		t.Fatal("merchant cooldown blocked an existing QR")
	}
	api.wechatDeniedUntil.Store(0)
	corrupt.Store(true)
	if _, err = g.Query(context.Background(), id); err == nil {
		t.Fatal("unsigned response accepted")
	}
	corrupt.Store(false)
	block, _ := aes.NewCipher(secret)
	enc, _ := cipher.NewGCM(block)
	nonce := "123456789012"
	ciphertext := enc.Seal(nil, []byte(nonce), []byte(transaction()), []byte("transaction"))
	body := fmt.Sprintf(`{"id":"evt","event_type":"TRANSACTION.SUCCESS","resource_type":"encrypt-resource","resource":{"algorithm":"AEAD_AES_256_GCM","original_type":"transaction","associated_data":"transaction","nonce":%q,"ciphertext":%q}}`, nonce, base64.StdEncoding.EncodeToString(ciphertext))
	send := func(data string, code int) {
		req := httptest.NewRequest("POST", nativeNotifyPath, strings.NewReader(data))
		req.Header = signed(body)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != code {
			t.Fatalf("callback %d want %d", rec.Code, code)
		}
	}
	send(body+" ", 401)
	send(body, 204)
	if err = s.ReconcileNative(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	if call("list", "", "", 200).Expires != 0 {
		t.Fatal("callback alone unlocked grant")
	}
	api.wechatBuyer = "all"
	if !call("list", "", "", 200).Enabled {
		t.Fatal("explicit public checkout not enabled")
	}
	api.wechatBuyer = "paused"
	paid.Store(true)
	send(body, 204)
	send(body, 204)
	deadline := time.Now().Add(5 * time.Second)
	for {
		out := call("list", "", "", 200)
		if out.Orders[0].Status == "paid" {
			if out.Expires < now.Unix()+7*86400 || out.Expires > now.Unix()+7*86400+10 || out.Orders[0].Payment.Channel != "wechat" {
				t.Fatal("incorrect grant")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("automatic grant timed out")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if receipt, err := g.LookupRefund(context.Background(), "test_refund"); err != nil || receipt.Amount != 3900 || receipt.Order != id {
		t.Fatal(receipt, err)
	}
	corrupt.Store(true)
	if _, err := g.LookupRefund(context.Background(), "test_refund"); err == nil {
		t.Fatal("accepted unsigned refund")
	}
	corrupt.Store(false)
	if err = g.Close(context.Background(), id); err != nil {
		t.Fatal(err)
	}
}

func TestNativeOfflineConfig(t *testing.T) {
	dir := t.TempDir()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	platform, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1025), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	save := func(name string, data []byte) {
		path := filepath.Join(dir, name)
		if err := host.CreatePrivateFile(path, data); err != nil {
			t.Fatal(err)
		}
		t.Setenv("CCBOX_WECHAT_"+name+"_FILE", path)
	}
	pk, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := x509.MarshalPKIXPublicKey(&platform.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	save("CERT", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	save("PRIVATE_KEY", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pk}))
	save("PUBLIC_KEY", pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub}))
	save("API_V3_KEY", []byte(strings.Repeat("X", 32)+"\n"))
	t.Setenv("CCBOX_WECHAT_MCHID", "1000000001")
	t.Setenv("CCBOX_WECHAT_APPID", "wx0123456789abcdef")
	t.Setenv("CCBOX_WECHAT_PUBLIC_KEY_ID", "PUB_KEY_ID_10000000000000000000000000000001")
	t.Setenv("CCBOX_WECHAT_NOTIFY_URL", "https://merchant.invalid"+nativeNotifyPath)
	t.Setenv("CCBOX_WECHAT_ENABLED", "0")
	t.Setenv("CCBOX_WECHAT_BUYER", "")
	if err = run([]string{"check-wechat"}); err == nil {
		t.Fatal("missing buyer scope accepted")
	}
	t.Setenv("CCBOX_WECHAT_BUYER", strings.Repeat("a", 32))
	if err = run([]string{"check-wechat"}); err != nil {
		t.Fatal(err)
	}
	if g, err := wxFromEnv(); g != nil || err != nil {
		t.Fatal("preflight enabled payments")
	}
	t.Setenv("CCBOX_WECHAT_ENABLED", "1")
	t.Setenv("CCBOX_WECHAT_BUYER", "paused")
	if g, err := wxFromEnv(); g == nil || err != nil {
		t.Fatal(err)
	}
	t.Setenv("CCBOX_WECHAT_API_V3_KEY_FILE", filepath.Join(dir, "PUBLIC_KEY"))
	if g, err := wxFromEnv(); err == nil || g != nil {
		t.Fatal("invalid secret allowed")
	}
}
