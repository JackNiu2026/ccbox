package main

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sylvinus/agent-vm/internal/host"
	"github.com/sylvinus/agent-vm/internal/payment"
)

const (
	aliEndpoint   = "https://openapi.alipay.com/gateway.do"
	aliNotifyPath = "/v1/account/payments/alipay/notify"
	aliTime       = "2006-01-02 15:04:05"
)

var (
	errAli       = errors.New("支付宝返回结果未通过核验")
	errAliConfig = errors.New("支付宝配置无效，请核对商户号、应用和密钥文件")
	aliZone      = time.FixedZone("CST", 8*3600)
	aliTrade     = regexp.MustCompile("^[0-9]{12,64}$")
	aliMoney     = regexp.MustCompile("^[0-9]{1,9}([.][0-9]{1,2})?$")
)

type aliGateway struct {
	merchant, app, buyer string
	mode                 string
	key                  *rsa.PrivateKey
	platform             *rsa.PublicKey
	client               *http.Client
}

func loadAliConfig() (*aliGateway, error) {
	env := func(k string) string { return os.Getenv("CCBOX_ALIPAY_" + k) }
	g := &aliGateway{merchant: env("SELLER_ID"), app: env("APPID"), buyer: env("BUYER"), client: &http.Client{Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if !regexp.MustCompile("^2088[0-9]{12}$").MatchString(g.merchant) || !regexp.MustCompile("^[0-9]{16}$").MatchString(g.app) || (g.buyer != "all" && g.buyer != "paused" && !regexp.MustCompile("^[0-9a-f]{32}$").MatchString(g.buyer)) {
		return nil, errAliConfig
	}
	switch g.mode = env("CHECKOUT"); g.mode {
	case "", "page":
		g.mode = "page"
	case "precreate", "precreate_then_page":
	default:
		return nil, errAliConfig
	}
	path := env("PRIVATE_KEY_FILE")
	if host.CheckPrivateFile(path) != nil {
		return nil, errAliConfig
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, errAliConfig
	}
	block, _ := pem.Decode(b)
	if block == nil {
		return nil, errAliConfig
	}
	key, e := x509.ParsePKCS8PrivateKey(block.Bytes)
	if e != nil {
		return nil, errAliConfig
	}
	priv, ok := key.(*rsa.PrivateKey)
	if !ok || priv.N.BitLen() != 2048 || priv.Validate() != nil {
		return nil, errAliConfig
	}
	g.key = priv
	for _, name := range []string{"APP_PUBLIC_KEY_FILE", "PUBLIC_KEY_FILE"} {
		b, e = os.ReadFile(env(name))
		if e != nil {
			return nil, errAliConfig
		}
		block, _ = pem.Decode(b)
		if block == nil {
			return nil, errAliConfig
		}
		pub, e := x509.ParsePKIXPublicKey(block.Bytes)
		if e != nil {
			return nil, errAliConfig
		}
		pk, ok := pub.(*rsa.PublicKey)
		if !ok || pk.N.BitLen() != 2048 || pk.Equal(&priv.PublicKey) != (name == "APP_PUBLIC_KEY_FILE") {
			return nil, errAliConfig
		}
		if name == "PUBLIC_KEY_FILE" {
			g.platform = pk
		}
	}
	return g, nil
}
func (g *aliGateway) Identity() (string, string) { return g.merchant, g.app }
func aliCanonical(v url.Values, notify bool) string {
	fields := make([]string, 0, len(v))
	for k := range v {
		if k != "sign" && (!notify || k != "sign_type") && v.Get(k) != "" {
			fields = append(fields, k)
		}
	}
	sort.Strings(fields)
	for i, k := range fields {
		fields[i] = k + "=" + v.Get(k)
	}
	return strings.Join(fields, "&")
}
func (g *aliGateway) verify(raw []byte, encoded string) bool {
	sig, e := base64.StdEncoding.DecodeString(encoded)
	if e != nil {
		return false
	}
	hash := sha256.Sum256(raw)
	return rsa.VerifyPKCS1v15(g.platform, crypto.SHA256, hash[:], sig) == nil
}
func (g *aliGateway) params(method string, biz map[string]any) (url.Values, error) {
	raw, e := json.Marshal(biz)
	if e != nil {
		return nil, e
	}
	v := url.Values{"method": {method}, "app_id": {g.app}, "charset": {"utf-8"}, "sign_type": {"RSA2"}, "format": {"JSON"}, "version": {"1.0"}, "timestamp": {time.Now().In(aliZone).Format(aliTime)}, "biz_content": {string(raw)}}
	if method == "alipay.trade.page.pay" || method == "alipay.trade.precreate" {
		v.Set("notify_url", "https://ccbox.org"+aliNotifyPath)
	}
	hash := sha256.Sum256([]byte(aliCanonical(v, false)))
	sig, e := rsa.SignPKCS1v15(rand.Reader, g.key, crypto.SHA256, hash[:])
	if e != nil {
		return nil, e
	}
	v.Set("sign", base64.StdEncoding.EncodeToString(sig))
	return v, nil
}
func yuan(fen int) string { return fmt.Sprintf("%d.%02d", fen/100, fen%100) }
func aliFen(amount string) int {
	if !aliMoney.MatchString(amount) {
		return -1
	}
	y, f, _ := strings.Cut(amount, ".")
	n, e := strconv.Atoi(y + (f + "00")[:2])
	if e != nil {
		return -1
	}
	return n
}
func aliUnix(value string) int64 {
	t, e := time.ParseInLocation(aliTime, value, aliZone)
	if e != nil {
		return 0
	}
	return t.Unix()
}
func validAliQR(code string) bool {
	u, err := url.Parse(code)
	return err == nil && len(code) <= 512 && u.Scheme == "https" && u.Host == "qr.alipay.com" && u.User == nil && len(u.Path) > 1 && u.Fragment == "" && !strings.ContainsAny(code, " \\")
}

func (g *aliGateway) Create(ctx context.Context, i payment.Intent) (payment.Checkout, error) {
	if i.Channel != payment.Alipay || i.Merchant != g.merchant || i.Currency != "CNY" || !nativeOrderID.MatchString(i.Order) || i.AmountFen <= 0 || i.Expires <= time.Now().Unix() {
		return payment.Checkout{}, errAli
	}
	biz := map[string]any{"out_trade_no": i.Order, "seller_id": g.merchant, "subject": i.Description, "total_amount": yuan(i.AmountFen)}
	biz["time_expire"] = time.Unix(i.Expires, 0).In(aliZone).Format(aliTime)
	if i.AlipayPrecreate {
		if i.AlipayEmbed || (g.mode != "precreate" && g.mode != "precreate_then_page") {
			return payment.Checkout{}, errAliConfig
		}
		biz["product_code"] = "FACE_TO_FACE_PAYMENT"
		r, err := g.call(ctx, "alipay.trade.precreate", biz)
		if err != nil {
			return payment.Checkout{}, err
		}
		if r["out_trade_no"] != i.Order || !validAliQR(r["qr_code"]) {
			return payment.Checkout{}, errAli
		}
		return payment.Checkout{QRCodeURL: r["qr_code"]}, nil
	}
	if i.AlipayEmbed {
		biz["qr_pay_mode"] = "4"
		biz["qrcode_width"] = 208
	}
	biz["product_code"] = "FAST_INSTANT_TRADE_PAY"
	v, e := g.params("alipay.trade.page.pay", biz)
	if e != nil {
		return payment.Checkout{}, e
	}
	return payment.Checkout{CashierURL: aliEndpoint + "?" + v.Encode()}, nil
}
func (g *aliGateway) VerifyNotification(h http.Header, raw []byte) (string, string, error) {
	v, e := url.ParseQuery(string(raw))
	if e != nil || !strings.EqualFold(strings.TrimSpace(strings.Split(h.Get("Content-Type"), ";")[0]), "application/x-www-form-urlencoded") {
		return "", "", errAli
	}
	for k, vals := range v {
		if len(vals) != 1 || strings.ContainsAny(k, "&=") {
			return "", "", errAli
		}
	}
	if v.Get("sign_type") != "RSA2" || v.Get("app_id") != g.app || v.Get("seller_id") != g.merchant || !nativeOrderID.MatchString(v.Get("out_trade_no")) || !aliTrade.MatchString(v.Get("trade_no")) || aliFen(v.Get("total_amount")) <= 0 || v.Get("notify_id") == "" || len(v.Get("notify_id")) > 128 || !g.verify([]byte(aliCanonical(v, true)), v.Get("sign")) {
		return "", "", errAli
	}
	switch v.Get("trade_status") {
	case "TRADE_SUCCESS", "TRADE_FINISHED", "TRADE_CLOSED", "WAIT_BUYER_PAY":
	default:
		return "", "", errAli
	}
	return v.Get("out_trade_no"), v.Get("notify_id"), nil
}

// Verify the original response object bytes, never reserialize before verification.
func (g *aliGateway) call(ctx context.Context, method string, biz map[string]any) (map[string]string, error) {
	v, e := g.params(method, biz)
	if e != nil {
		return nil, e
	}
	req, e := http.NewRequestWithContext(ctx, "POST", aliEndpoint, strings.NewReader(v.Encode()))
	if e != nil {
		return nil, errAli
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded;charset=utf-8")
	res, e := g.client.Do(req)
	if e != nil {
		return nil, errAli
	}
	defer res.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if e != nil || len(raw) >= 1<<20 || res.StatusCode != 200 {
		return nil, errAli
	}
	var wrapper map[string]json.RawMessage
	if json.Unmarshal(raw, &wrapper) != nil {
		return nil, errAli
	}
	body := wrapper[strings.ReplaceAll(method, ".", "_")+"_response"]
	var sig string
	if len(body) == 0 || json.Unmarshal(wrapper["sign"], &sig) != nil || !g.verify(body, sig) {
		return nil, errAli
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil {
		return nil, errAli
	}
	out := map[string]string{}
	for k, b := range fields {
		var value string
		if json.Unmarshal(b, &value) == nil {
			out[k] = value
		} else if aliMoney.Match(b) {
			out[k] = string(b)
		}
	}
	if out["app_id"] != "" && out["app_id"] != g.app || out["seller_id"] != "" && out["seller_id"] != g.merchant {
		return nil, errAli
	}
	if out["code"] != "10000" && !(method == "alipay.trade.query" && out["code"] == "40004" && out["sub_code"] == "ACQ.TRADE_NOT_EXIST") {
		if method == "alipay.trade.precreate" && out["code"] == "40006" &&
			(out["sub_code"] == "isv.insufficient-isv-permissions" || out["sub_code"] == "isv.insufficient-user-permissions") &&
			(out["out_trade_no"] == "" || out["out_trade_no"] == biz["out_trade_no"]) && out["qr_code"] == "" && out["trade_no"] == "" {
			return nil, payment.ErrPrecreateDenied
		}
		if method == "alipay.trade.refund" && (out["trade_no"] == "" || out["trade_no"] == biz["trade_no"]) && (out["out_request_no"] == "" || out["out_request_no"] == biz["out_request_no"]) {
			switch out["sub_code"] {
			case "ACQ.SELLER_BALANCE_NOT_ENOUGH":
				return nil, payment.RefundBalance
			case "ACQ.ACCESS_FORBIDDEN", "isv.insufficient-isv-permissions", "isv.insufficient-user-permissions":
				return nil, payment.RefundPermission
			case "ACQ.REFUND_AMT_NOT_EQUAL_TOTAL", "ACQ.REASON_TRADE_REFUND_FEE_ERR", "ACQ.REFUND_FEE_ERROR", "ACQ.DISCORDANT_REPEAT_REQUEST":
				return nil, payment.RefundLimit
			case "ACQ.TRADE_STATUS_ERROR", "ACQ.TRADE_NOT_EXIST", "ACQ.REASON_TRADE_STATUS_INVALID", "ACQ.TRADE_HAS_CLOSE", "ACQ.TRADE_HAS_FINISHED", "ACQ.TRADE_NOT_ALLOW_REFUND", "ACQ.REASON_TRADE_BEEN_FREEZEN":
				return nil, payment.RefundTradeState
			}
		}
		return nil, errAli
	}
	return out, nil
}
func (g *aliGateway) Query(ctx context.Context, id string) (payment.Settlement, error) {
	s := payment.Settlement{Channel: payment.Alipay, Merchant: g.merchant, AppID: g.app, Order: id, Currency: "CNY"}
	r, e := g.call(ctx, "alipay.trade.query", map[string]any{"out_trade_no": id})
	if e != nil {
		return s, e
	}
	if r["code"] == "40004" {
		s.State = "MISSING"
		return s, nil
	}
	if r["out_trade_no"] != id || !aliTrade.MatchString(r["trade_no"]) || (r["trans_currency"] != "" && r["trans_currency"] != "CNY") {
		return s, errAli
	}
	s.Transaction = r["trade_no"]
	s.AmountFen = aliFen(r["total_amount"])
	s.PaidAt = aliUnix(r["send_pay_date"])
	switch r["trade_status"] {
	case "TRADE_SUCCESS", "TRADE_FINISHED":
		if s.PaidAt == 0 || s.AmountFen <= 0 {
			return s, errAli
		}
		s.State = "SUCCESS"
		s.Success = true
	case "TRADE_CLOSED":
		s.State = "CLOSED"
		if s.PaidAt > 0 {
			s.State = "REFUND"
		}
	case "WAIT_BUYER_PAY":
		s.State = "NOTPAY"
	default:
		return s, errAli
	}
	return s, nil
}
func (g *aliGateway) Close(ctx context.Context, id string) error {
	r, e := g.call(ctx, "alipay.trade.close", map[string]any{"out_trade_no": id})
	if e != nil || r["out_trade_no"] != id {
		return errAli
	}
	return nil
}
func (g *aliGateway) Refund(ctx context.Context, txn, number string, fen int) error {
	if !aliTrade.MatchString(txn) || fen <= 0 {
		return errAli
	}
	r, e := g.call(ctx, "alipay.trade.refund", map[string]any{"trade_no": txn, "out_request_no": number, "refund_amount": yuan(fen), "refund_reason": "CCBox 软件授权全额退款"})
	if e != nil {
		return e
	}
	if r["trade_no"] != txn {
		return errAli
	}
	return nil
}
func (g *aliGateway) OrderRefund(ctx context.Context, id, number string) (payment.RefundReceipt, error) {
	r, e := g.call(ctx, "alipay.trade.fastpay.refund.query", map[string]any{"out_trade_no": id, "out_request_no": number, "query_options": []string{"gmt_refund_pay"}})
	if e != nil || r["refund_status"] != "REFUND_SUCCESS" || r["out_trade_no"] != id || r["out_request_no"] != number || !aliTrade.MatchString(r["trade_no"]) {
		return payment.RefundReceipt{}, errAli
	}
	return payment.RefundReceipt{Order: id, Transaction: r["trade_no"], ID: "ali_" + number, Number: number, Currency: "CNY", Status: "SUCCESS", Total: int64(aliFen(r["total_amount"])), Amount: int64(aliFen(r["refund_amount"])), Completed: aliUnix(r["gmt_refund_pay"])}, nil
}
