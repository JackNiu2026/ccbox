package workbench

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image/png"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/sylvinus/agent-vm/internal/license"
	"github.com/sylvinus/agent-vm/internal/payment"
)

// Only the local unlocked desktop may use the host account session. Browsing
// the catalog sends neither a bearer token nor a device identifier.
func (s *Server) serviceStore(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	trusted := s.hasTrustedView(r)
	epoch, ok := s.account.accessFor(trusted, false)
	if !trusted || !ok || !s.localVMStorage() || s.desktopEntry || s.clientOnly {
		http.Error(w, "请在本机 CCBox 窗口解锁后打开产品订购", http.StatusForbidden)
		return
	}
	var reply struct {
		Categories     []license.Category         `json:"categories"`
		Products       []license.Product          `json:"products"`
		Orders         []license.Order            `json:"orders"`
		Expires        *int64                     `json:"account_expires"`
		AlipayPayments bool                       `json:"alipay_payments,omitempty"`
		AlipayEmbed    bool                       `json:"alipay_embed,omitempty"`
		AlipayFrameURL string                     `json:"alipay_frame_url,omitempty"`
		AlipayFrame    string                     `json:"alipay_frame,omitempty"`
		AlipayQR       string                     `json:"alipay_qr,omitempty"`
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
		reply.AlipayFrameURL = ""
		reply.AlipayFrame = ""
		reply.AlipayQR = ""
		reply.WechatQR = ""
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
	// Browser QR display is read-only. Never forward it as another payment.
	showQR := in.Action == "open-qr"
	if showQR {
		if in.Target == "" || (in.Channel != "wechat" && in.Channel != "alipay") {
			requestError(w, errors.New("请选择订单和付款方式"))
			return
		}
		in.Action = "list"
	}
	body := map[string]string{"action": in.Action, "target": in.Target, "revision": strconv.Itoa(in.Revision), "username": in.Username}
	if showQR {
		body["target"], body["revision"] = "", "0"
	}
	if in.Action == "pay" || (in.Action == "create" && (in.Channel == "wechat" || in.Channel == "alipay")) {
		body["channel"] = in.Channel
	}
	if in.Action == "pay" && in.Channel == "alipay" {
		switch in.Checkout {
		case "embed":
			body["checkout"] = "embed"
		case "browser": // Omit the field for older servers.
		default:
			requestError(w, errors.New("请选择支付宝付款方式"))
			return
		}
	}
	onlineMu.Lock()
	if err := s.signedInCallLocked(r.Context(), "/v1/account/orders", body, &reply); err != nil {
		onlineMu.Unlock()
		var remote *onlineError
		if errors.As(err, &remote) && remote.Status == http.StatusTooManyRequests {
			if remote.RetryAfter > 0 {
				w.Header().Set("Retry-After", strconv.Itoa(remote.RetryAfter))
			}
			http.Error(w, err.Error(), http.StatusTooManyRequests)
			return
		}
		if onlineCode(err) == "order_accepted" {
			w.Header().Set("X-Cage-Recovery", "order_accepted")
			http.Error(w, license.ErrOrderAccepted.Error(), http.StatusServiceUnavailable)
			return
		}
		if in.Action == "pay" && onlineCode(err) == "payment_pending" {
			http.Error(w, license.ErrNativeBusy.Error(), http.StatusServiceUnavailable)
			return
		}
		if errors.Is(err, errOnlineNetwork) && in.Action != "list" {
			http.Error(w, err.Error(), http.StatusGatewayTimeout)
			return
		}
		if (in.Action == "pay" || in.Action == "create") && in.Channel == "wechat" && onlineCode(err) == "wechat_unavailable" {
			http.Error(w, license.ErrWeChatUnavailable.Error(), http.StatusUnprocessableEntity)
			return
		}
		if in.Action == "pay" && in.Channel == "alipay" && onlineCode(err) == "alipay_unavailable" {
			http.Error(w, payment.ErrPrecreateDenied.Error(), http.StatusUnprocessableEntity)
			return
		}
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
	// Only the host issues frame tickets. Signed gateway URLs never enter store JSON.
	reply.AlipayFrame = ""
	target, frame := reply.AlipayURL, reply.AlipayFrameURL
	reply.AlipayURL, reply.AlipayFrameURL = "", ""
	if in.Action == "pay" && (in.Channel == "wechat" || in.Channel == "alipay") && target == "" && frame == "" &&
		reply.WechatQR == "" && reply.AlipayQR == "" && !slices.ContainsFunc(reply.Orders, func(o license.Order) bool {
		return o.ID == in.Target && o.Status != "" && o.Status != "pending"
	}) {
		// No verified payment material. Reconcile instead of showing a blank
		// cashier or encouraging the buyer to submit the order again.
		http.Error(w, license.ErrNativeBusy.Error(), http.StatusServiceUnavailable)
		return
	}
	if reply.WechatQR != "" {
		match := slices.ContainsFunc(reply.Orders, func(o license.Order) bool {
			return o.ID == in.Target && o.PayChannel == "wechat" && o.Status == "pending" &&
				o.Product.Kind == license.LicenseProduct && reply.ServerTime > 0 && o.Expires > reply.ServerTime
		})
		if !match || in.Action != "pay" || in.Channel != "wechat" || !reply.WechatPayments || reply.MockPayments ||
			target != "" || frame != "" || reply.AlipayQR != "" || !validPaymentPNG(reply.WechatQR) {
			requestError(w, errors.New("微信付款码与订单不匹配，请刷新订单"))
			return
		}
	}
	if target != "" || frame != "" || reply.AlipayQR != "" {
		idx := slices.IndexFunc(reply.Orders, func(o license.Order) bool {
			return o.ID == in.Target && o.PayChannel == "alipay" && o.Status == "pending" && o.Product.Kind == license.LicenseProduct
		})
		if in.Action != "pay" || in.Channel != "alipay" || !reply.AlipayPayments || reply.MockPayments || idx < 0 {
			requestError(w, errors.New("订单状态已变化，请刷新订单"))
			return
		}
		order := reply.Orders[idx]
		switch {
		case in.Checkout == "embed" && target == "" && reply.AlipayEmbed && frame != "" && reply.AlipayQR == "" && validPageMode(frame, in.Target, true, order.Product.Price) && order.Expires > reply.ServerTime && reply.ServerTime > 0:
			reply.AlipayFrame = s.aliFrame.issue(epoch, frame, order.ID, in.Username, order.Expires-reply.ServerTime)
		case in.Checkout == "embed" && reply.AlipayEmbed && target == "" && frame == "" && reply.ServerTime > 0 && order.Expires > reply.ServerTime && validPaymentPNG(reply.AlipayQR):
			// Authenticated precreate QR. Never expose signed URLs in store JSON.
		case in.Checkout == "browser" && frame == "" && reply.AlipayQR == "" && validPageMode(target, in.Target, false, order.Product.Price):
			if reply.Paused || epoch.Err() != nil || r.Context().Err() != nil || (reply.ServerTime > 0 && order.Expires-reply.ServerTime < 65) {
				requestError(w, errors.New("订单状态已变化，请刷新订单"))
				return
			}
			if launchPagePay(target, in.Target) != nil {
				requestError(w, errors.New("未能确认支付宝收银台已打开，请检查默认浏览器。若已付款请刷新状态，未付款请在原订单重试"))
				return
			}
		default:
			requestError(w, errors.New("支付宝收银台与订单不匹配，请刷新订单"))
			return
		}
	}
	s.aliFrame.reconcile(in.Username, reply.Orders)
	pngData := reply.WechatQR
	if pngData == "" {
		pngData = reply.AlipayQR
	}
	qr := s.payQR.reconcile(epoch, in.Username, reply.Orders, reply.ServerTime, in.Target, pngData)
	if showQR {
		idx := slices.IndexFunc(reply.Orders, func(o license.Order) bool { return o.ID == in.Target })
		if idx < 0 || reply.MockPayments || reply.Paused || (in.Channel == "wechat" && !reply.WechatPayments) || (in.Channel == "alipay" && !reply.AlipayPayments) {
			requestError(w, errors.New("付款码不可用，请刷新订单"))
			return
		}
		order := reply.Orders[idx]
		// Return the updated status to the app if the buyer already paid.
		if order.Status == "pending" {
			if qr == nil || qr.id != order.ID || qr.channel != in.Channel || reply.ServerTime <= 0 || order.Expires-reply.ServerTime < 65 {
				requestError(w, errors.New("付款码已变化，请刷新订单"))
				return
			}
			if err := s.payQR.launch(r.Context(), qr); err != nil {
				requestError(w, errors.New("未能确认付款码已打开，请检查默认浏览器"))
				return
			}
		}
	}
	jsonReply(w, reply)
}

func validPaymentPNG(encoded string) bool {
	if len(encoded) > 64<<10 {
		return false
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return false
	}
	size, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || size.Width != 256 || size.Height != 256 {
		return false
	}
	_, err = png.Decode(bytes.NewReader(raw))
	return err == nil
}
