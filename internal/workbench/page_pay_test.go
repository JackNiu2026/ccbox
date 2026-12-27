package workbench

import (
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
