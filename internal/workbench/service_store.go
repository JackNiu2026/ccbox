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
		http.Error(w, "请在本机 CCBox 窗口解锁后打开服务中心", http.StatusForbidden)
		return
	}
	var reply struct {
		Categories     []license.Category         `json:"categories"`
		Products       []license.Product          `json:"products"`
		Orders         []license.Order            `json:"orders"`
		Expires        int64                      `json:"account_expires"`
		AlipayPayments bool                       `json:"alipay_payments,omitempty"`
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
	}
	if !readJSON(w, r, &in, 1024) {
		return
	}
	body := map[string]string{"action": in.Action, "target": in.Target, "revision": strconv.Itoa(in.Revision), "username": in.Username}
	if in.Action == "pay" || (in.Action == "create" && (in.Channel == "wechat" || in.Channel == "alipay")) {
		body["channel"] = in.Channel
	}
	if err := s.signedInCall(r.Context(), "/v1/account/orders", body, &reply); err != nil {
		if onlineCode(err) == "product_changed" || onlineCode(err) == "account_changed" {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		requestError(w, err)
		return
	}
	if reply.AlipayURL != "" {
		// Never return signed checkout URLs to the WebView or launch on a list response.
		target := reply.AlipayURL
		reply.AlipayURL = ""
		if in.Action != "pay" || in.Channel != "alipay" || !reply.AlipayPayments || reply.MockPayments ||
			!slices.ContainsFunc(reply.Orders, func(o license.Order) bool {
				return o.ID == in.Target && o.PayChannel == "alipay" && o.Status == "pending" && o.Product.Kind == license.LicenseProduct
			}) ||
			!validPagePay(target, in.Target) || launchPagePay(target) != nil {
			requestError(w, errors.New("无法打开支付宝收银台，请在原订单重试"))
			return
		}
	}
	// The order result is final even if the independent grant download fails.
	// Re-open the store to recover from a lost response without paying again.
	if (in.Action == "pay" || in.Action == "list" || in.Action == "cancel") &&
		slices.ContainsFunc(reply.Orders, func(o license.Order) bool {
			return o.Product.Kind == license.LicenseProduct && o.Payment != nil && (o.Status == "paid" || o.Status == "refunded" || o.Status == "review")
		}) {
		cached, _ := s.loadOnlineRecord()
		local, _ := s.licenseStatus()
		if reply.Expires <= time.Now().Unix() {
			// An expired account has no new grant to fetch. Preserve independent
			// offline licenses and only update the displayed account term.
			if cached != nil && cached.Username == in.Username {
				onlineMu.Lock()
				s.rememberAccountTerm(onlineAccount{ID: cached.User, Expires: reply.Expires})
				onlineMu.Unlock()
			}
		} else if cached == nil || cached.Expires != reply.Expires || local.State != "active" {
			view, err := s.refreshOnlineGrant(r.Context())
			reply.SyncPending = err != nil || view.AccountExpires != reply.Expires
		}
	}
	jsonReply(w, reply)
}
