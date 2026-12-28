package workbench

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Only open a server-issued Alipay page-pay URL for this exact order.
// Never pass URLs through a command shell or an embedded guest browser.
func validPagePay(target, id string) bool {
	return validPageMode(target, id, false, 0)
}

func validPageMode(target, id string, embed bool, fen int) bool {
	const endpoint = "https://openapi.alipay.com/gateway.do?"
	if !strings.HasPrefix(target, endpoint) || len(target) > 4096 || strings.ContainsAny(target, "#\r\n\t \"\\") {
		return false
	}
	v, err := url.ParseQuery(strings.TrimPrefix(target, endpoint))
	if err != nil || v.Encode() != strings.TrimPrefix(target, endpoint) {
		return false
	}
	for _, vals := range v {
		if len(vals) != 1 {
			return false
		}
	}
	var b struct {
		ID     string `json:"out_trade_no"`
		Code   string `json:"product_code"`
		Mode   string `json:"qr_pay_mode"`
		Width  int    `json:"qrcode_width"`
		Amount string `json:"total_amount"`
	}
	if json.Unmarshal([]byte(v.Get("biz_content")), &b) != nil || b.ID != id || id == "" || b.Code != "FAST_INSTANT_TRADE_PAY" {
		return false
	}
	if fen > 0 && b.Amount != fmt.Sprintf("%d.%02d", fen/100, fen%100) {
		return false
	}
	if embed {
		if b.Mode != "4" || b.Width != 208 || fen <= 0 {
			return false
		}
	} else if b.Mode != "" && b.Mode != "2" {
		return false
	}
	return v.Get("method") == "alipay.trade.page.pay" && v.Get("sign_type") == "RSA2" && v.Get("sign") != "" && v.Get("notify_url") == "https://ccbox.org/v1/account/payments/alipay/notify"
}
func launchPagePay(target, id string) error {
	if !validPagePay(target, id) {
		return errors.New("支付宝收银台地址无效")
	}
	return openPagePay(target)
}
