package workbench

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/sylvinus/agent-vm/internal/license"
)

// Only the local unlocked desktop may use the host account session. Browsing
// the catalog sends neither a bearer token nor a device identifier.
func (s *Server) serviceStore(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	trusted := s.hasTrustedView(r)
	if _, ok := s.account.accessFor(trusted, false); !trusted || !ok || !s.localVMStorage() || s.desktopEntry || s.clientOnly {
		http.Error(w, "请在本机 CCBox 窗口解锁后打开产品订购", http.StatusForbidden)
		return
	}
	var reply struct {
		Categories     []license.Category         `json:"categories"`
		Products       []license.Product          `json:"products"`
		Orders         []license.Order            `json:"orders"`
		Expires        *int64                     `json:"account_expires"`
		AlipayPayments bool                       `json:"alipay_payments,omitempty"`
		AlipayScan     bool                       `json:"alipay_scan,omitempty"`
		AlipayQR       string                     `json:"alipay_qr,omitempty"`
		AlipayPageOnly bool                       `json:"alipay_page_only,omitempty"`
		AlipayURL      string                     `json:"alipay_url,omitempty"`
		WechatPayments bool                       `json:"wechat_payments,omitempty"`
		WechatQR       string                     `json:"wechat_qr,omitempty"`
		MockPayments   bool                       `json:"mock_payments,omitempty"`
		SyncPending    bool                       `json:"sync_pending,omitempty"`
		Events         []license.EntitlementEvent `json:"events,omitempty"`
		Recommended    string                     `json:"recommended,omitempty"`
		Paused         bool                       `json:"paused,omitempty"`
		ServerTime     int64                      `json:"server_time,omitempty"`
	}
	if r.Method == http.MethodGet {
		if err := onlineCall(r.Context(), "/v1/account/catalog", "", map[string]string{}, &reply); err != nil {
			requestError(w, errors.New("商品目录暂不可用，请稍后重试"))
			return
		}
		reply.AlipayURL = ""
		reply.AlipayQR = ""
		jsonReply(w, reply)
		return
	}
	if !s.onlineEnabled() {
		requestError(w, errOnlineDisabled)
		return
	}
	var in struct {
		Action   string `json:"action"`
		Username string `json:"username"`
		Target   string `json:"target"`
		Revision int    `json:"revision"`
		Channel  string `json:"channel"`
		Checkout string `json:"checkout"`
	}
	if !readJSON(w, r, &in, 1024) {
		return
	}
	body := map[string]string{"action": in.Action, "target": in.Target, "revision": strconv.Itoa(in.Revision), "username": in.Username}
	if in.Action == "pay" || (in.Action == "create" && (in.Channel == "wechat" || in.Channel == "alipay")) {
		body["channel"] = in.Channel
	}
	if in.Action == "pay" && in.Channel == "alipay" {
		switch in.Checkout {
		case "qr":
			body["checkout"] = "qr"
		case "browser": // Omit the field for older servers.
		default:
			requestError(w, errors.New("请选择支付宝付款方式"))
			return
		}
	}
	onlineMu.Lock()
	if err := s.signedInCallLocked(r.Context(), "/v1/account/orders", body, &reply); err != nil {
		onlineMu.Unlock()
		if onlineCode(err) == "product_changed" || onlineCode(err) == "account_changed" {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		requestError(w, err)
		return
	}
	// The order result is final even if the independent grant download fails.
	// Re-open the store to recover from a lost response without paying again.
	if (in.Action == "pay" || in.Action == "list" || in.Action == "cancel") &&
		slices.ContainsFunc(reply.Orders, func(o license.Order) bool {
			return o.Product.Kind == license.LicenseProduct && o.Payment != nil && (o.Status == "paid" || o.Status == "refunded" || o.Status == "review")
		}) {
		cached, err := s.loadOnlineRecord()
		if reply.Expires == nil || *reply.Expires < 0 || err != nil || cached == nil || cached.Username != in.Username {
			reply.SyncPending = true
		} else if err = s.reduceAccountTerm(cached.User, *reply.Expires); err != nil {
			reply.SyncPending = true
		} else if *reply.Expires > time.Now().Unix() {
			device, e := license.DeviceID()
			grant, verifyErr := verifyLicense(cached.Grant, device)
			if cached.Expires != *reply.Expires || e != nil || verifyErr != nil || grant.Account != cached.User || !grant.Active(time.Now()) {
				v, e := s.refreshGrantLocked(r.Context())
				reply.SyncPending = e != nil || v.AccountExpires != *reply.Expires
			}
		}
	}
	onlineMu.Unlock()
	if reply.AlipayURL != "" || reply.AlipayQR != "" || reply.AlipayPageOnly {
		// Never return signed checkout URLs to the WebView or launch on a list response.
		target := reply.AlipayURL
		reply.AlipayURL = ""
		if in.Action != "pay" || in.Channel != "alipay" || !reply.AlipayPayments || reply.MockPayments ||
			!slices.ContainsFunc(reply.Orders, func(o license.Order) bool {
				return o.ID == in.Target && o.PayChannel == "alipay" && o.Status == "pending" && o.Product.Kind == license.LicenseProduct
			}) {
			requestError(w, errors.New("订单状态已变化，请刷新订单"))
			return
		}
		if target == "" {
			if in.Checkout != "qr" || !reply.AlipayScan || reply.AlipayPageOnly == (reply.AlipayQR != "") {
				requestError(w, errors.New("请刷新订单后重试"))
				return
			}
		} else if in.Checkout != "browser" || reply.AlipayQR != "" || reply.AlipayPageOnly || launchPagePay(target, in.Target) != nil {
			requestError(w, errors.New("未能确认支付宝收银台已打开，请检查默认浏览器。若已付款请刷新状态，未付款请在原订单重试"))
			return
		}
	}
	jsonReply(w, reply)
}
