package license

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sylvinus/agent-vm/internal/payment"
)

// Provider shares the transactional order and entitlement ledgers. Each worker
// only leases its own channel's attempts, even if both gateways are enabled.
type Provider struct {
	*Store
	gateway payment.Native
	channel string
}

func (s *Store) Provider(channel string) Provider {
	var g payment.Native
	switch channel {
	case payment.WeChat:
		g = s.native
	case payment.Alipay:
		g = s.alipay
	}
	return Provider{s, g, channel}
}

func (s *Store) OrderProvider(id string) Provider {
	var c string
	if s.commerce != nil {
		_ = s.commerce.QueryRow("SELECT channel FROM native_attempts WHERE order_id=?", id).Scan(&c)
	}
	return s.Provider(c)
}

func (s *Store) EnableNative(g payment.Native) error { return s.EnableProvider(payment.WeChat, g) }
func (s *Store) EnableProvider(channel string, g payment.Native) error {
	if s.sandbox || s.commerce == nil || g == nil || s.Provider(channel).gateway != nil {
		return ErrPaymentUnavailable
	}
	m, a := g.Identity()
	var conflict bool
	if err := s.commerce.QueryRow("SELECT EXISTS(SELECT 1 FROM native_attempts WHERE channel=? AND closed=0 AND (merchant<>? OR app<>?))", channel, m, a).Scan(&conflict); err != nil {
		return err
	}
	if m == "" || a == "" || conflict {
		return ErrPaymentUnavailable
	}
	switch channel {
	case payment.WeChat:
		s.native = g
	case payment.Alipay:
		s.alipay = g
	default:
		return ErrPaymentUnavailable
	}
	return nil
}
func (s *Store) NativeEnabled() bool   { return s.native != nil }
func (s *Store) AlipayEnabled() bool   { return s.alipay != nil }
func (s *Store) PaymentsEnabled() bool { return s.NativeEnabled() || s.AlipayEnabled() }

// HasWeChatCheckout is only used during a merchant permission cooldown.
// Never expose another account's QR or initiate another prepay on this path.
func (s *Store) HasWeChatCheckout(account, id string, list bool, now time.Time) bool {
	var found bool
	err := s.commerce.QueryRow(`SELECT EXISTS(SELECT 1 FROM native_attempts a JOIN orders o ON o.id=a.order_id
 WHERE o.account=? AND (? OR o.id=?) AND o.status='pending' AND o.expires>?
 AND a.channel='wechat' AND a.closed=0 AND a.qr<>'')`, account, list, id, now.Unix()).Scan(&found)
	return err == nil && found
}

func (s Provider) nativeIntent(o Order) payment.Intent {
	m, _ := s.gateway.Identity()
	return payment.Intent{Channel: s.channel, Merchant: m, Order: o.ID, Currency: "CNY", AmountFen: o.Product.Price, Expires: o.Expires, Description: fmt.Sprintf("CCBox %d 天软件授权", o.Product.Days)}
}

// AlipayFrame returns the persisted QR, or signs an embedded presentation of
// the same page-pay order. The mode comes only from merchant configuration.
func (s Provider) AlipayFrame(ctx context.Context, account, id string, now time.Time, mode string) (string, error) {
	if s.channel != payment.Alipay {
		return "", ErrPaymentUnavailable
	}
	saved, err := s.nativeQR(ctx, account, id, now, mode)
	if err != nil {
		return "", err
	}
	// Never convert an already issued precreate QR to a page checkout.
	if !strings.HasPrefix(saved, "https://openapi.alipay.com/gateway.do?") {
		return saved, nil
	}
	o, err := s.order(account, id)
	if err != nil {
		return "", err
	}
	if o.Status != "pending" || o.ID != id {
		return "", ErrShopRequest
	}
	intent := s.nativeIntent(o)
	intent.AlipayEmbed = true
	checkout, err := s.gateway.Create(ctx, intent)
	if err != nil || checkout.CashierURL == "" {
		return "", ErrPaymentUnavailable
	}
	return checkout.CashierURL, nil
}

// Persist the attempt before calling the gateway and reuse the original checkout.
func (s Provider) NativeQR(ctx context.Context, account, id string, now time.Time) (string, error) {
	return s.nativeQR(ctx, account, id, now, "")
}

func (s Provider) nativeQR(ctx context.Context, account, id string, now time.Time, mode string) (string, error) {
	if s.gateway == nil {
		return "", ErrPaymentUnavailable
	}
	m, a := s.gateway.Identity()
	var qr string
	var firstAttempt bool
	var intent payment.Intent
	err := s.withCatalog(func(_ string, c *Catalog) error {
		o, err := s.order(account, id)
		if err != nil {
			return err
		}
		if c.Paused || !licenseSKU(o.Product) {
			return ErrPaymentUnavailable
		}
		if o.Status != "pending" || o.Created > now.Unix() || o.Expires <= now.Unix() {
			return ErrShopRequest
		}
		if o.Expires-now.Unix() < 65 {
			return ErrNativeExpiring
		}
		intent = s.nativeIntent(o)
		direct := s.channel == payment.Alipay && (mode == "precreate" || mode == "precreate_then_page")
		insert, err := s.commerce.Exec("INSERT OR IGNORE INTO native_attempts(order_id,merchant,app,next_check,channel,precreate) VALUES(?,?,?,?,?,?)", id, m, a, now.Unix()+5, s.channel, direct)
		if err != nil {
			return err
		}
		n, err := insert.RowsAffected()
		if err != nil {
			return err
		}
		firstAttempt = n == 1
		var busy int64
		if err = s.commerce.QueryRow("SELECT qr,busy_until,precreate FROM native_attempts WHERE order_id=? AND merchant=? AND app=? AND closed=0 AND channel=?", id, m, a, s.channel).Scan(&qr, &busy, &intent.AlipayPrecreate); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrPaymentUnavailable
			}
			return err
		}
		if busy > now.Unix() {
			return ErrNativeBusy
		}
		if qr != "" {
			return nil
		}
		if intent.AlipayPrecreate && !direct {
			// The earlier request might have succeeded. Do not issue a second
			// payment instrument to a browser-only client or after a rollout change.
			return ErrNativeBusy
		}
		_, err = s.commerce.Exec("UPDATE native_attempts SET busy_until=? WHERE order_id=?", now.Unix()+15, id)
		return err
	})
	if err != nil || qr != "" {
		return qr, err
	}
	checkout, callErr := s.gateway.Create(ctx, intent)
	if firstAttempt && intent.AlipayPrecreate && errors.Is(callErr, payment.ErrPrecreateDenied) {
		if mode != "precreate_then_page" {
			return "", s.releaseRejected(id, now, payment.ErrPrecreateDenied)
		}
		// Only a signed, definitive permission refusal on the first attempt
		// can switch to the separately contracted website product.
		result, e := s.commerce.Exec(`UPDATE native_attempts SET precreate=0
 WHERE order_id=? AND channel='alipay' AND merchant=? AND app=? AND precreate=1
 AND busy_until=? AND qr='' AND checks=0 AND closed=0 AND event_id IS NULL
 AND EXISTS(SELECT 1 FROM orders WHERE id=? AND status='pending' AND txn IS NULL)`, id, m, a, now.Unix()+15, id)
		if e != nil {
			return "", e
		}
		if n, _ := result.RowsAffected(); n != 1 {
			return "", ErrNativeBusy
		}
		intent.AlipayPrecreate = false
		checkout, callErr = s.gateway.Create(ctx, intent)
	}
	value := checkout.QRCodeURL
	if s.channel == payment.Alipay && !intent.AlipayPrecreate {
		value = checkout.CashierURL
	}
	if callErr != nil || value == "" {
		if firstAttempt && s.channel == payment.WeChat && errors.Is(callErr, ErrWeChatUnavailable) {
			return "", s.releaseRejected(id, now, ErrWeChatUnavailable)
		}
		_, _ = s.commerce.Exec("UPDATE native_attempts SET busy_until=0 WHERE order_id=? AND channel=? AND busy_until=?", id, s.channel, now.Unix()+15)
		return "", ErrNativeBusy
	}
	r, err := s.commerce.Exec(`UPDATE native_attempts SET qr=?,busy_until=0,next_check=min(next_check,?)
 WHERE order_id=? AND channel=? AND merchant=? AND app=? AND busy_until=? AND qr='' AND closed=0
 AND EXISTS(SELECT 1 FROM orders WHERE id=? AND status='pending')`, value, now.Unix()+5, id, s.channel, m, a, now.Unix()+15, id)
	if err != nil {
		return "", err
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return "", ErrShopRequest
	}
	return value, nil
}

// Only a verified refusal on the very first request can release an unused
// reservation. A retry may follow a lost success response and stays bound.
func (s Provider) releaseRejected(id string, now time.Time, refusal error) error {
	tx, err := s.commerce.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	m, a := s.gateway.Identity()
	r, err := tx.Exec(`DELETE FROM native_attempts WHERE order_id=? AND channel=? AND merchant=? AND app=?
 AND busy_until=? AND qr='' AND closed=0 AND checks=0 AND event_id IS NULL
 AND EXISTS(SELECT 1 FROM orders WHERE id=? AND status='pending' AND txn IS NULL)`, id, s.channel, m, a, now.Unix()+15, id)
	if err != nil {
		return err
	}
	if n, err := r.RowsAffected(); err != nil || n != 1 {
		return ErrNativeBusy
	}
	if _, err = tx.Exec("INSERT OR IGNORE INTO events(order_id,kind,ts) VALUES(?,?,?)", id, s.channel+"_prepay_denied", now.Unix()); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return refusal
}

var ErrWeChatUnavailable = errors.New("微信支付暂不可用，未生成付款码。请改用其他支付方式或稍后再试。")
var ErrNativeExpiring = errors.New("订单即将过期，请返回订单列表，等待订单过期或取消后重新下单")
var ErrNativeBusy = errors.New("支付结果待核对，请稍后刷新原订单，已付款请勿重复支付")
var ErrAlipayCancelPending = errors.New("支付宝暂未查到交易，订单尚未取消。若不再购买，请关闭收银台，等待订单到期后自动核对。")

// The notification is a wake-up only. A verified query is authoritative.
// Duplicate events coalesce on order_id, including across restarts.
func (s Provider) NotifyNative(id, event string, now time.Time) error {
	if s.gateway == nil {
		return ErrPaymentUnavailable
	}
	m, a := s.gateway.Identity()
	if event == "" || len(event) > 128 {
		return ErrShopRequest
	}
	r, err := s.commerce.Exec(`UPDATE native_attempts SET event_id=coalesce(event_id,?),next_check=min(next_check,?)
 WHERE order_id=? AND merchant=? AND app=? AND channel=?`, event, now.Unix(), id, m, a, s.channel)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return ErrNotFound
	}
	return nil
}

// A checkout can be cancelled locally only before the first prepay. After
// that, wait for authoritative CLOSED or successful settlement.
func (s Provider) CancelNative(ctx context.Context, account, id string, now time.Time) error {
	if s.gateway == nil {
		return ErrPaymentUnavailable
	}
	var remote bool
	err := s.withCatalog(func(_ string, _ *Catalog) error {
		o, err := s.order(account, id)
		if err != nil {
			return err
		}
		if o.Status == "cancelled" {
			return nil
		}
		if o.Status != "pending" || !licenseSKU(o.Product) {
			return ErrShopRequest
		}
		var until int64
		err = s.commerce.QueryRow("SELECT busy_until FROM native_attempts WHERE order_id=? AND channel=?", id, s.channel).Scan(&until)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrShopRequest
		}
		if err != nil {
			return err
		}
		if until > now.Unix() {
			return ErrNativeBusy
		}
		remote = true
		_, err = s.commerce.Exec("UPDATE native_attempts SET busy_until=? WHERE order_id=?", now.Unix()+15, id)
		return err
	})
	if err != nil || !remote {
		return err
	}
	defer s.commerce.Exec("UPDATE native_attempts SET busy_until=0 WHERE order_id=?", id)
	// Close can race with payment; a transport error can also hide success.
	_ = s.gateway.Close(ctx, id)
	result, err := s.gateway.Query(ctx, id)
	// A signed page-pay link may still be usable even if no trade exists yet.
	// Keep the attempt open for reconciliation until the original deadline plus grace.
	if err == nil && s.channel == payment.Alipay && result.State == "MISSING" && !result.Success {
		return ErrAlipayCancelPending
	}
	if err != nil || (!result.Success && result.State != "CLOSED") {
		return ErrNativeBusy
	}
	return s.applyNative(id, result, now)
}

func (s Provider) ReconcileNative(ctx context.Context, now time.Time) error {
	if s.gateway == nil {
		return ErrPaymentUnavailable
	}
	var delayed error
	for range 16 {
		if err := ctx.Err(); err != nil {
			return err
		}
		var id string
		var expiry, lease int64
		var status string
		// Lease a due row; if the process crashes it becomes due again automatically.
		err := s.commerce.QueryRow(`UPDATE native_attempts SET checks=checks+1,
 next_check=?+CASE WHEN checks<3 THEN 10 WHEN checks<10 THEN 30 ELSE 120 END
 WHERE order_id=(SELECT order_id FROM native_attempts WHERE closed=0 AND next_check<=? AND busy_until<=? AND channel=? ORDER BY next_check LIMIT 1)
 RETURNING order_id,next_check`, now.Unix(), now.Unix(), now.Unix(), s.channel).Scan(&id, &lease)
		if errors.Is(err, sql.ErrNoRows) {
			return delayed
		}
		if err != nil {
			return err
		}
		if err = s.commerce.QueryRow("SELECT expires,status FROM orders WHERE id=?", id).Scan(&expiry, &status); err != nil {
			return err
		}
		// A captured receipt survived a crash. Its grant must not depend on
		// the availability of the upstream service after restart.
		if status == "processing" || status == "paid" || status == "cancelled" || status == "exception" {
			if err = s.applyNative(id, payment.Settlement{}, now); err != nil {
				return err
			}
			continue
		}
		result, queryErr := s.gateway.Query(ctx, id)
		m, a := s.gateway.Identity()
		reason := "query_unresolved"
		switch {
		case queryErr != nil:
		case result.Order != id || result.Merchant != m || result.AppID != a || result.Channel != s.channel,
			result.State == "SUCCESS", result.State == "CLOSED", result.State == "REFUND", result.State == "PAYERROR":
			if err = s.applyNative(id, result, now); err != nil {
				return err
			}
			continue
		case now.Unix() < expiry:
			continue
		case result.State == "MISSING" && s.channel == payment.Alipay && now.Unix() >= expiry+300:
			result.State = "CLOSED"
			if err = s.applyNative(id, result, now); err != nil {
				return err
			}
			continue
		case result.State == "NOTPAY":
			reason = "close_unresolved"
			if s.gateway.Close(ctx, id) == nil {
				// A successful close request still needs independent confirmation.
				if now.Unix() <= expiry+86400 {
					continue
				}
				if confirmed, e := s.gateway.Query(ctx, id); e == nil && (confirmed.State == "CLOSED" || confirmed.State == "SUCCESS") {
					if err = s.applyNative(id, confirmed, now); err != nil {
						return err
					}
					continue
				}
			}
		}
		delayed = ErrNativeBusy
		if now.Unix() > expiry+86400 {
			if err = s.parkNative(id, reason, lease, now); err != nil {
				return err
			}
		}
	}
	return delayed
}

// Leave ambiguous attempts open and bound to the original merchant. The
// lease comparison preserves a notification received during the last query.
func (s Provider) parkNative(id, reason string, lease int64, now time.Time) error {
	return s.withCatalog(func(_ string, _ *Catalog) error {
		tx, err := s.commerce.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		res, err := tx.Exec("UPDATE native_attempts SET qr='',review_detail=?,next_check=253402300799 WHERE order_id=? AND closed=0 AND next_check=? AND EXISTS(SELECT 1 FROM orders WHERE id=? AND status IN ('pending','expired','checking'))", reason, id, lease, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		if _, err = tx.Exec("UPDATE orders SET status='checking' WHERE id=?", id); err != nil {
			return err
		}
		if _, err = tx.Exec("INSERT OR IGNORE INTO events(order_id,kind,ts) VALUES(?,?,?)", id, reason, now.Unix()); err != nil {
			return err
		}
		return tx.Commit()
	})
}

// Schedule an authenticated operator recheck. Never reopen a hard mismatch.
func (s Provider) RecheckNative(account, id string, now time.Time) error {
	if s.gateway == nil {
		return ErrPaymentUnavailable
	}
	m, a := s.gateway.Identity()
	r, err := s.commerce.Exec("UPDATE native_attempts SET next_check=min(next_check,?) WHERE order_id=? AND closed=0 AND merchant=? AND app=? AND channel=? AND EXISTS(SELECT 1 FROM orders WHERE id=? AND account=? AND status='checking')", now.Unix(), id, m, a, s.channel, id, account)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n != 1 {
		r, err = s.commerce.Exec("UPDATE native_audits SET due=? WHERE order_id=? AND EXISTS(SELECT 1 FROM orders JOIN native_attempts ON order_id=id WHERE id=? AND account=? AND merchant=? AND channel=? AND status='paid')", now.Unix(), id, id, account, m, s.channel)
		if err != nil {
			return err
		}
		if count, _ := r.RowsAffected(); count != 1 {
			return ErrShopRequest
		}
	}
	return nil
}

func (s Provider) applyNative(id string, result payment.Settlement, now time.Time) error {
	return s.withCatalog(func(_ string, _ *Catalog) error {
		m, a := s.gateway.Identity()
		var account string
		var done, unissued bool
		err := s.commerce.QueryRow(`SELECT account,closed,qr='' AND event_id IS NULL AND txn IS NULL FROM orders JOIN native_attempts ON id=order_id WHERE id=? AND merchant=? AND app=? AND channel=?`, id, m, a, s.channel).Scan(&account, &done, &unissued)
		if err != nil || done {
			return err
		}
		o, err := s.order(account, id)
		if err != nil {
			return err
		}
		if !licenseSKU(o.Product) {
			return ErrShopData
		}
		switch o.Status {
		case "pending", "expired", "checking":
			// Closing a WeChat order that never issued a QR can return an empty
			// appid. This exception cannot be used to authorize any payment.
			emptyClose := s.channel == payment.WeChat && unissued && result.State == "CLOSED" &&
				result.AppID == "" && result.Transaction == "" && result.PaidAt == 0 && !result.Success
			if result.Order != id || result.Merchant != m || (result.AppID != a && !emptyClose) || result.Channel != s.channel {
				o.Status = "exception"
				err = s.transition(o, "identity_mismatch", now)
			} else if result.State == "SUCCESS" {
				var used bool
				if err = s.commerce.QueryRow("SELECT EXISTS(SELECT 1 FROM orders WHERE txn=? AND id<>?)", result.Transaction, id).Scan(&used); err != nil {
					return err
				}
				if used || !s.nativeIntent(o).Accepts(result) || result.PaidAt < o.Created || result.PaidAt > now.Unix()+300 {
					o.Status = "exception"
					err = s.transition(o, "settlement_mismatch", now)
				} else {
					o.Payment = &Payment{ID: result.Transaction, Channel: s.channel, Amount: result.AmountFen, Currency: "CNY", PaidAt: result.PaidAt}
					o.Status, o.Fulfillment = "processing", "queued"
					err = s.transition(o, "captured", now)
				}
			} else if result.State == "CLOSED" {
				if now.Unix() >= o.Expires {
					o.Status = "expired"
				} else {
					o.Status = "cancelled"
				}
				err = s.transition(o, s.channel+"_closed", now)
			} else if result.State == "REFUND" || result.State == "PAYERROR" {
				o.Status = "exception"
				err = s.transition(o, "manual_review", now)
			} else {
				return nil
			}
		case "processing", "paid", "exception", "cancelled":
		default:
			return ErrShopData
		}
		if err != nil {
			return err
		}
		if o.Status == "processing" {
			if err = s.deliverLocked(account, o, now); err != nil {
				if !errors.Is(err, ErrAccountOff) && !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrShopData) {
					return err
				}
				o.Status = "exception"
				if err = s.transition(o, "manual_review", now); err != nil {
					return err
				}
			}
		}
		var detail any
		if o.Status == "exception" {
			data, e := json.Marshal(result)
			if e != nil {
				return e
			}
			detail = string(data)
		}
		_, err = s.commerce.Exec("UPDATE native_attempts SET closed=1,qr='',review_detail=? WHERE order_id=?", detail, id)
		return err
	})
}

// Preserve the original WeChat API for existing callers.
func (s *Store) NativeQR(ctx context.Context, account, id string, now time.Time) (string, error) {
	return s.Provider(payment.WeChat).NativeQR(ctx, account, id, now)
}
func (s *Store) NotifyNative(id, event string, now time.Time) error {
	return s.Provider(payment.WeChat).NotifyNative(id, event, now)
}
func (s *Store) CancelNative(ctx context.Context, account, id string, now time.Time) error {
	p := s.OrderProvider(id)
	if p.channel == "" {
		_, err := s.ShopOrders(account, "cancel", id, 0, now)
		return err
	}
	return p.CancelNative(ctx, account, id, now)
}
func (s *Store) ReconcileNative(ctx context.Context, now time.Time) error {
	return s.Provider(payment.WeChat).ReconcileNative(ctx, now)
}
func (s *Store) RecheckNative(account, id string, now time.Time) error {
	return s.OrderProvider(id).RecheckNative(account, id, now)
}
func (s *Store) AuditNative(ctx context.Context, now time.Time) error {
	return s.Provider(payment.WeChat).AuditNative(ctx, now)
}
func (s *Store) RecordNativeRefund(ctx context.Context, account, id, number string, now time.Time) error {
	return s.OrderProvider(id).RecordNativeRefund(ctx, account, id, number, now)
}
