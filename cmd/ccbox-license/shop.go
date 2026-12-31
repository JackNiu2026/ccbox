package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/skip2/go-qrcode"
	"github.com/sylvinus/agent-vm/internal/license"
	"github.com/sylvinus/agent-vm/internal/payment"
	"github.com/sylvinus/agent-vm/internal/supply"
)

// Only read methods can be reached from the store or administrator routes.
type supplierAPI interface {
	Connect(context.Context) (supply.Shop, error)
	Items(context.Context) ([]supply.Group, error)
	Detail(context.Context, string) (supply.Detail, error)
	Quote(context.Context, supply.Spec) (supply.Quote, error)
}

func catalogError(err error) error {
	switch {
	case errors.Is(err, license.ErrShopChanged):
		return apiError{http.StatusConflict, err.Error()}
	case errors.Is(err, license.ErrShopData), errors.Is(err, license.ErrShopPrice):
		return badRequest(err.Error())
	default:
		return err
	}
}

func (a *adminServer) categories(r *http.Request, _ string) (any, error) {
	var k license.Category
	if err := decodeBody(r, &k); err != nil {
		return nil, err
	}
	updated, err := a.store.SaveCategory(k)
	if err != nil {
		return nil, catalogError(err)
	}
	a.audit.recordBy(actor(r), a.now(), "products.category", fmt.Sprintf("%s · %s · 启用 %t", updated.ID, updated.Name, updated.Enabled), clientAddress(r))
	return updated, nil
}

func (a *adminServer) storeOrders(r *http.Request, _ string) (any, error) {
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	rows, total, err := a.store.AdminOrders(strings.TrimSpace(q.Get("q")), q.Get("status"), offset, a.now())
	if err != nil {
		return nil, err
	}
	stats, err := a.store.CommerceStats(a.now())
	return map[string]any{"orders": rows, "total": total, "stats": stats, "alipay_payments": a.store.AlipayEnabled(), "wechat_payments": a.store.NativeEnabled(), "mock_payments": a.store.MockPayments()}, err
}

func (a *adminServer) verifyNative(r *http.Request, _ string) (any, error) {
	var in struct {
		Account, Order, Action, Number string
		Amount                         int
	}
	if err := decodeBody(r, &in); err != nil {
		return nil, err
	}
	if !a.store.PaymentsEnabled() || !nativeOrderID.MatchString(in.Order) {
		return nil, badRequest("支付订单不可用")
	}
	var err error
	switch in.Action {
	case "recheck":
		err = a.store.RecheckNative(in.Account, in.Order, a.now())
	case "alipay_refund":
		a.audit.recordBy(actor(r), a.now(), "products.verify", fmt.Sprintf("%s alipay_refund_requested %d", in.Order, in.Amount), clientAddress(r))
		err = a.store.RefundAlipay(r.Context(), in.Account, in.Order, in.Amount, a.now())
	case "refund":
		err = a.store.RecordNativeRefund(r.Context(), in.Account, in.Order, in.Number, a.now())
	default:
		return nil, badRequest("未知核对操作")
	}
	if err != nil {
		var reason payment.RefundFailure
		if errors.As(err, &reason) {
			a.audit.recordBy(actor(r), a.now(), "products.verify", in.Order+" "+string(reason), clientAddress(r))
			return nil, badRequest(reason.Error())
		}
		return nil, badRequest("核对未完成，请检查原订单、商户退款单号、退款状态、金额及授权变动记录")
	}
	a.audit.recordBy(actor(r), a.now(), "products.verify", in.Order+" "+in.Action, clientAddress(r))
	return map[string]bool{"ok": true}, nil
}

func (a *adminServer) refundMock(r *http.Request, _ string) (any, error) {
	var in struct {
		Account  string `json:"account"`
		Order    string `json:"order"`
		Decision string `json:"decision"`
	}
	if err := decodeBody(r, &in); err != nil {
		return nil, err
	}
	if in.Decision != "approve" && in.Decision != "deny" {
		return nil, badRequest("请明确审核结果")
	}
	if err := a.store.ReviewRefund(in.Account, in.Order, in.Decision == "approve", a.now()); err != nil {
		if errors.Is(err, license.ErrShopRequest) || errors.Is(err, license.ErrNotFound) {
			return nil, badRequest("订单或授权已变更，请复核后再操作")
		}
		return nil, err
	}
	a.audit.recordBy(actor(r), a.now(), "products.refund", in.Order+" "+in.Decision, clientAddress(r))
	return map[string]bool{"ok": true}, nil
}

func (a *adminServer) supplyLookup(r *http.Request, _ string) (any, error) {
	var in struct {
		Action string
		Spec   supply.Spec
	}
	if err := decodeBody(r, &in); err != nil {
		return nil, err
	}
	if a.supplier == nil {
		return nil, badRequest("请先在服务器配置供货商户和密钥文件")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 7*time.Second)
	defer cancel()
	var result any
	var err error
	switch in.Action {
	case "connect":
		result, err = a.supplier.Connect(ctx)
	case "items":
		result, err = a.supplier.Items(ctx)
	case "detail":
		result, err = a.supplier.Detail(ctx, in.Spec.Code)
	case "quote":
		result, err = a.supplier.Quote(ctx, in.Spec)
	default:
		return nil, badRequest("不支持此供货操作")
	}
	if err != nil {
		return nil, badRequest(err.Error())
	}
	return result, nil
}

// Only fixed variants without custom buyer fields are publishable. Recheck
// this at checkout because a merchant can change its required inputs.
func available(ctx context.Context, client supplierAPI, b license.Binding) error {
	if client == nil || !b.Spec.Valid() {
		return supply.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	d, err := client.Detail(ctx, b.Spec.Code)
	if err != nil {
		return err
	}
	switch strings.TrimSpace(string(d.Widget)) {
	case "", "null", "[]", "{}", `""`:
	default:
		return errors.New("此商品要求额外资料，暂不支持自动下单")
	}
	q, err := client.Quote(ctx, b.Spec)
	if err != nil {
		return err
	}
	if q.Stock <= 0 {
		return errors.New("当前规格暂无库存")
	}
	if q.Cost > b.Ceiling {
		return errors.New("最新采购价超出限价")
	}
	return nil
}

func (a *adminServer) products(r *http.Request, _ string) (any, error) {
	if r.Method == "GET" {
		c, err := a.store.Catalog()
		return map[string]any{"products": c.Products, "categories": c.Categories, "bindings": c.Bindings, "configured": a.supplier != nil, "recommended": c.Recommended, "paused": c.Paused, "alipay_payments": a.store.AlipayEnabled(), "wechat_payments": a.store.NativeEnabled(), "mock_payments": a.store.MockPayments()}, err
	}
	var in struct {
		license.Product
		Binding *license.Binding `json:"binding"`
		Enabled *bool            `json:"enabled"`
	}
	if err := decodeBody(r, &in); err != nil {
		return nil, err
	}
	if in.Enabled == nil {
		return nil, badRequest("请选择上架状态")
	}
	in.Product.Enabled = *in.Enabled
	if in.Kind == license.PartnerProduct && in.Product.Enabled {
		if in.Binding == nil {
			return nil, badRequest("缺少供货规格")
		}
		if err := available(r.Context(), a.supplier, *in.Binding); err != nil {
			return nil, badRequest(err.Error())
		}
	}
	before, after, err := a.store.SaveProduct(in.Product, in.Binding)
	if err != nil {
		return nil, catalogError(err)
	}
	a.audit.recordBy(actor(r), a.now(), "products.update", fmt.Sprintf("%s · %d → %d 分 · 上架 %t → %t", after.ID, before.Price, after.Price, before.Enabled, after.Enabled), clientAddress(r))
	return after, nil
}

func (a *accountAPI) catalog(r *http.Request, _ accountRequest, _ string) (any, error) {
	if !a.limiter.allow("catalog:"+clientAddress(r), 240, time.Minute, a.now()) {
		return nil, tooMany()
	}
	c, err := a.store.Catalog()
	if err != nil {
		return nil, err
	}
	items := slices.DeleteFunc(c.Products, func(p license.Product) bool {
		return !c.Listed(p) || p.Kind == license.PartnerProduct && a.supplier == nil
	})
	groups := slices.DeleteFunc(c.Categories, func(k license.Category) bool { return !k.Enabled })
	now := a.now().Unix()
	alipay := a.store.AlipayEnabled() && a.alipayBuyer == "all"
	wechat := a.store.NativeEnabled() && a.wechatBuyer == "all" && now >= a.wechatDeniedUntil.Load()
	return map[string]any{"products": items, "categories": groups, "recommended": c.Recommended, "paused": c.Paused, "alipay_payments": alipay, "alipay_embed": alipay, "wechat_payments": wechat, "mock_payments": a.store.MockPayments(), "server_time": now}, nil
}

func (a *adminServer) storefront(r *http.Request, _ string) (any, error) {
	var input struct {
		Recommended string `json:"recommended"`
		Paused      bool   `json:"paused"`
	}
	if err := decodeBody(r, &input); err != nil {
		return nil, err
	}
	if err := a.store.SetStorefront(input.Recommended, input.Paused); err != nil {
		return nil, catalogError(err)
	}
	a.audit.recordBy(actor(r), a.now(), "products.settings", fmt.Sprintf("%s paused=%v", input.Recommended, input.Paused), clientAddress(r))
	return map[string]bool{"ok": true}, nil
}

func checkoutPNG(code string) (string, error) {
	png, err := qrcode.Encode(code, qrcode.Medium, 256)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(png), nil
}

func (a *accountAPI) orders(r *http.Request, in accountRequest, token string) (any, error) {
	now := a.now()
	budgets := []rateBudget{{"orders:" + clientAddress(r), 90, time.Minute}}
	if in.Action == "list" {
		// Give shared networks room for multiple cashiers while preventing
		// a single device from consuming the whole polling allowance.
		budgets = []rateBudget{{"order-list:" + clientAddress(r), 240, time.Minute}, {"order-device:" + in.Device, 24, time.Minute}}
	}
	if wait := a.limiter.reserve(now, budgets...); wait > 0 {
		return nil, publicError{status: http.StatusTooManyRequests, code: "rate_limited", err: errors.New("订单请求频繁，请稍后重试"), retryAfter: int((wait + time.Second - 1) / time.Second)}
	}
	account, err := a.store.Account(token, in.Device, now)
	if err != nil {
		return nil, err
	}
	if account.Username != in.Username {
		return nil, reject(http.StatusConflict, "account_changed", "当前账户已切换，请刷新后重试")
	}
	// Restrict new checkouts, never block cancellation, callbacks or recovery of existing payments.
	wechat := a.store.NativeEnabled() && (a.wechatBuyer == "all" || a.wechatBuyer != "" && a.wechatBuyer == account.ID)
	// A verified Native permission denial is merchant-wide. Stop offering
	// new checkouts briefly, but do not interrupt already issued QR codes.
	if wechat && now.Unix() < a.wechatDeniedUntil.Load() {
		wechat = a.store.HasWeChatCheckout(account.ID, in.Target, in.Action == "list", now)
		if !wechat && in.Channel == "wechat" && (in.Action == "pay" || in.Action == "create") {
			return nil, reject(http.StatusUnprocessableEntity, "wechat_unavailable", license.ErrWeChatUnavailable.Error())
		}
	}
	alipay := a.store.AlipayEnabled() && (a.alipayBuyer == "all" || a.alipayBuyer == account.ID)
	revision, _ := strconv.Atoi(in.Revision)
	if in.Action == "create" {
		if !a.store.MockPayments() && !(wechat && in.Channel == "wechat" || alipay && in.Channel == "alipay") {
			return nil, reject(501, "payment_unavailable", license.ErrPaymentUnavailable.Error())
		}
		c, err := a.store.Catalog()
		if err != nil {
			return nil, err
		}
		idx := slices.IndexFunc(c.Products, func(p license.Product) bool { return p.ID == in.Target && p.Revision == revision && c.Listed(p) })
		if idx < 0 {
			return nil, reject(409, "product_changed", license.ErrShopChanged.Error())
		}
		if !a.store.MockPayments() && c.Products[idx].Kind != license.LicenseProduct {
			return nil, reject(501, "payment_unavailable", license.ErrPaymentUnavailable.Error())
		}
		if c.Products[idx].Kind == license.PartnerProduct {
			if !a.limiter.allow("quote:"+account.ID, 12, time.Minute, now) {
				return nil, tooMany()
			}
			if err = available(r.Context(), a.supplier, c.Bindings[in.Target]); err != nil {
				return nil, reject(422, "unavailable", "该规格暂不可售，请稍后重试或联系商家")
			}
		}
	}
	var qr, aliQR, cashier, frame string
	var pageOnly bool
	action := in.Action
	if action == "cancel" && a.store.PaymentsEnabled() {
		err = a.store.CancelNative(r.Context(), account.ID, in.Target, now)
		action = "list"
	}
	if action == "refund" {
		err = a.store.RequestRefund(token, in.Device, account.ID, in.Target, a.now())
		action = "list"
	}
	if action == "pay" {
		if in.Channel == "alipay" && alipay {
			provider := a.store.Provider("alipay")
			switch in.Checkout {
			case "embed", "qr":
				var code string
				if in.Checkout == "embed" || a.alipayMode == "precreate" || a.alipayMode == "precreate_then_page" {
					code, err = provider.AlipayFrame(r.Context(), account.ID, in.Target, now, a.alipayMode)
				} else {
					code, err = provider.NativeQR(r.Context(), account.ID, in.Target, now)
				}
				if err == nil {
					if validAliQR(code) {
						aliQR, err = checkoutPNG(code)
					} else if strings.HasPrefix(code, aliEndpoint+"?") {
						if in.Checkout == "embed" {
							frame = code
						} else {
							pageOnly = true
						}
					} else {
						err = license.ErrPaymentUnavailable
					}
				}
			case "":
				if a.alipayMode == "precreate" {
					err = license.ErrPaymentUnavailable
					break
				}
				cashier, err = provider.NativeQR(r.Context(), account.ID, in.Target, now)
				if err == nil && !strings.HasPrefix(cashier, aliEndpoint+"?") {
					err = license.ErrPaymentUnavailable
				}
			default:
				err = license.ErrShopRequest
			}
		} else if in.Channel == "wechat" && wechat {
			var code string
			code, err = a.store.NativeQR(r.Context(), account.ID, in.Target, now)
			if err == nil {
				qr, err = checkoutPNG(code)
			}
		} else {
			err = a.store.PayLicense(token, in.Device, account.ID, in.Target, in.Channel, a.now())
		}
		action = "list"
	}
	var items []license.Order
	if err == nil {
		items, err = a.store.ShopOrders(account.ID, action, in.Target, revision, a.now())
		if errors.Is(err, license.ErrOrderAccepted) || (err != nil && action == "list" && in.Action != "list") {
			return nil, reject(http.StatusServiceUnavailable, "order_accepted", license.ErrOrderAccepted.Error())
		}
	}
	switch {
	case errors.Is(err, license.ErrShopChanged):
		return nil, reject(http.StatusConflict, "product_changed", err.Error())
	case errors.Is(err, license.ErrNativeExpiring):
		return nil, reject(http.StatusBadRequest, "order_expiring", err.Error())
	case errors.Is(err, license.ErrWeChatUnavailable):
		a.wechatDeniedUntil.Store(a.now().Add(5 * time.Minute).Unix())
		return nil, reject(http.StatusUnprocessableEntity, "wechat_unavailable", err.Error())
	case errors.Is(err, payment.ErrPrecreateDenied):
		return nil, reject(http.StatusUnprocessableEntity, "alipay_unavailable", err.Error())
	case errors.Is(err, license.ErrNativeBusy), errors.Is(err, license.ErrAlipayCancelPending):
		return nil, reject(http.StatusServiceUnavailable, "payment_pending", err.Error())
	case errors.Is(err, license.ErrShopRequest):
		return nil, reject(http.StatusBadRequest, "invalid_order", err.Error())
	case errors.Is(err, license.ErrPaymentUnavailable):
		return nil, reject(http.StatusNotImplemented, "payment_unavailable", err.Error())
	case err != nil:
		return nil, err
	}
	events, expires, err := a.store.ServiceEvents(token, in.Device, a.now())
	if err != nil && in.Action != "list" {
		return nil, reject(http.StatusServiceUnavailable, "order_accepted", license.ErrOrderAccepted.Error())
	}
	if err == nil && a.store.MockPayments() {
		at := a.now()
		for i := range items {
			items[i].RefundPreview = items[i].RefundEstimate(expires, at)
		}
	}
	return map[string]any{"orders": items, "alipay_payments": alipay, "alipay_url": cashier, "alipay_embed": alipay, "alipay_frame_url": frame, "alipay_qr": aliQR, "alipay_page_only": pageOnly, "wechat_qr": qr, "account_expires": expires, "wechat_payments": wechat, "mock_payments": a.store.MockPayments(), "events": events, "server_time": a.now().Unix()}, err
}
