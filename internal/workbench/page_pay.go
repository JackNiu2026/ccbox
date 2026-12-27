package workbench

import (
	"encoding/json"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
)

// Only open a server-issued Alipay page-pay URL for this exact order.
// Never pass URLs through a command shell or an embedded guest browser.
func validPagePay(target, id string) bool {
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
		ID   string `json:"out_trade_no"`
		Code string `json:"product_code"`
	}
	return v.Get("method") == "alipay.trade.page.pay" && v.Get("sign_type") == "RSA2" && v.Get("sign") != "" && v.Get("notify_url") == "https://ccbox.org/v1/account/payments/alipay/notify" &&
		json.Unmarshal([]byte(v.Get("biz_content")), &b) == nil && b.ID == id && id != "" && b.Code == "FAST_INSTANT_TRADE_PAY"
}
func launchPagePay(target string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", target)
	case "darwin":
		cmd = exec.Command("/usr/bin/open", target)
	default:
		cmd = exec.Command("xdg-open", target)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
