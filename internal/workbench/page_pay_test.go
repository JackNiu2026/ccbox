package workbench

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestAlipayPageTarget(t *testing.T) {
	v := url.Values{"method": {"alipay.trade.page.pay"}, "sign_type": {"RSA2"}, "sign": {"test+/="}, "notify_url": {"https://ccbox.org/v1/account/payments/alipay/notify"}, "biz_content": {`{"out_trade_no":"123","product_code":"FAST_INSTANT_TRADE_PAY"}`}}
	target := "https://openapi.alipay.com/gateway.do?" + v.Encode()
	if !validPagePay(target, "123") || validPagePay(target, "other") {
		t.Fatal("unexpected binding")
	}
	for _, bad := range []string{strings.Replace(target, ".com/", ".com.example/", 1), target + "#other", target + "&sign=2", strings.Replace(target, "https:", "http:", 1), target + "\n"} {
		if validPagePay(bad, "123") {
			t.Fatal("accepted untrusted page")
		}
	}
}

func testAlipayFrameURL() string {
	v := url.Values{"method": {"alipay.trade.page.pay"}, "sign_type": {"RSA2"}, "sign": {"test-signature"}, "notify_url": {"https://ccbox.org/v1/account/payments/alipay/notify"}, "biz_content": {`{"out_trade_no":"ali-order","product_code":"FAST_INSTANT_TRADE_PAY","qr_pay_mode":"4","qrcode_width":208,"total_amount":"39.00"}`}}
	return "https://openapi.alipay.com/gateway.do?" + v.Encode()
}

func TestAlipayFrameIsolation(t *testing.T) {
	target := testAlipayFrameURL()
	if validPagePay(target, "ali-order") || !validPageMode(target, "ali-order", true, 3900) {
		t.Fatal("wrong presentation")
	}
	for _, bad := range []string{strings.Replace(target, "208", "209", 1), strings.Replace(target, ".com/", ".com.invalid/", 1), target + "#x", target + "&sign=test"} {
		if validPageMode(bad, "ali-order", true, 3900) {
			t.Fatal("unsafe Alipay URL")
		}
	}
	s := testServer(t)
	w := request(s, "GET", "/", "", "", true)
	csp := w.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "frame-src "+s.origin+aliFramePath+";") || strings.Contains(csp, "alipay.com") {
		t.Fatal("unexpected frame permissions", csp)
	}
}

func testEmbeddedTicket(t *testing.T, s *Server) {
	t.Helper()
	ticket := s.aliFrame.ticket
	if len(ticket) != 64 {
		t.Fatal("missing frame ticket")
	}
	fetch := func(value string, trusted bool, dest string, status int) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, aliFramePath+value, nil)
		r.SetPathValue("ticket", value)
		r.Header.Set("Sec-Fetch-Dest", dest)
		if trusted {
			r.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: trustedViewProof(s.token)})
		}
		w := httptest.NewRecorder()
		s.serveAlipayFrame(w, r)
		if w.Code != status {
			t.Fatalf("frame status %d", w.Code)
		}
		return w
	}
	fetch(ticket, false, "iframe", 404)
	fetch(ticket, true, "document", 404)
	fetch("wrong", true, "iframe", 404)
	w := fetch(ticket, true, "iframe", 200)
	if !strings.Contains(w.Body.String(), html.EscapeString(testAlipayFrameURL())) || !strings.Contains(w.Body.String(), "sandbox=") || strings.Contains(w.Body.String(), "allow-top-navigation") || w.Header().Get("X-Frame-Options") != "SAMEORIGIN" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'self'") {
		t.Fatal("unsafe checkout frame")
	}
	s.aliFrame.reconcile("store-buyer", nil)
	fetch(ticket, true, "iframe", 404)
}
