package license

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/sylvinus/agent-vm/internal/payment"
)

// EnableNative is a startup-only binding. Never redirect an outstanding
// checkout to another merchant or silently attach it to another app.
func (s *Store) EnableNative(g payment.Native) error {
	if s.sandbox || s.commerce == nil || g == nil || s.native != nil {
		return ErrPaymentUnavailable
	}
	m, a := g.Identity()
	var conflict bool
	if err := s.commerce.QueryRow("SELECT EXISTS(SELECT 1 FROM native_attempts WHERE closed=0 AND (merchant<>? OR app<>?))", m, a).Scan(&conflict); err != nil {
		return err
	}
	if m == "" || a == "" || conflict {
		return ErrPaymentUnavailable
	}
	s.native = g
	return nil
}
func (s *Store) NativeEnabled() bool { return s.native != nil }

func (s *Store) nativeIntent(o Order) payment.Intent {
	m, _ := s.native.Identity()
	return payment.Intent{Channel: payment.WeChat, Merchant: m, Order: o.ID, Currency: "CNY", AmountFen: o.Product.Price, Expires: o.Expires, Description: fmt.Sprintf("CCBox %d 天软件授权", o.Product.Days)}
}

// Record the attempt BEFORE contacting WeChat. Even if the process dies
// before saving code_url, a callback or scheduled query can recover it.
func (s *Store) NativeQR(ctx context.Context, account, id string, now time.Time) (string, error) {
	if s.native == nil {
		return "", ErrPaymentUnavailable
	}
	m, a := s.native.Identity()
	var qr string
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
		_, err = s.commerce.Exec("INSERT OR IGNORE INTO native_attempts(order_id,merchant,app,next_check) VALUES(?,?,?,?)", id, m, a, now.Unix()+5)
		if err != nil {
			return err
		}
		var busy int64
		if err = s.commerce.QueryRow("SELECT qr,busy_until FROM native_attempts WHERE order_id=? AND merchant=? AND app=? AND closed=0", id, m, a).Scan(&qr, &busy); err != nil {
			return err
		}
		if busy > now.Unix() {
			return ErrNativeBusy
		}
		if qr != "" {
			return nil
		}
		_, err = s.commerce.Exec("UPDATE native_attempts SET busy_until=? WHERE order_id=?", now.Unix()+15, id)
		return err
	})
	if err != nil || qr != "" {
		return qr, err
	}
	checkout, callErr := s.native.Create(ctx, intent)
	if callErr != nil || checkout.QRCodeURL == "" {
		_, _ = s.commerce.Exec("UPDATE native_attempts SET busy_until=0 WHERE order_id=?", id)
		return "", ErrNativeBusy
	}
	r, err := s.commerce.Exec("UPDATE native_attempts SET qr=?,busy_until=0,next_check=min(next_check,?) WHERE order_id=? AND closed=0 AND EXISTS(SELECT 1 FROM orders WHERE id=? AND status='pending')", checkout.QRCodeURL, now.Unix()+5, id, id)
	if err != nil {
		return "", err
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return "", ErrShopRequest
	}
	return checkout.QRCodeURL, nil
}

var ErrNativeExpiring = errors.New("订单即将过期，请返回订单列表，等待订单过期或取消后重新下单")
var ErrNativeBusy = errors.New("微信支付结果待核对，请稍后刷新原订单，已付款请勿重复支付")

// The notification is a wake-up only. A verified query is authoritative.
// Duplicate events coalesce on order_id, including across restarts.
func (s *Store) NotifyNative(id, event string, now time.Time) error {
	if s.native == nil {
		return ErrPaymentUnavailable
	}
	m, a := s.native.Identity()
	if event == "" || len(event) > 128 {
		return ErrShopRequest
	}
	r, err := s.commerce.Exec(`UPDATE native_attempts SET event_id=coalesce(event_id,?),next_check=min(next_check,?)
 WHERE order_id=? AND merchant=? AND app=?`, event, now.Unix(), id, m, a)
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
func (s *Store) CancelNative(ctx context.Context, account, id string, now time.Time) error {
	if s.native == nil {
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
		err = s.commerce.QueryRow("SELECT busy_until FROM native_attempts WHERE order_id=?", id).Scan(&until)
		if errors.Is(err, sql.ErrNoRows) {
			o.Status = "cancelled"
			return s.transition(o, "cancelled", now)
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
	_ = s.native.Close(ctx, id)
	result, err := s.native.Query(ctx, id)
	if err != nil || (!result.Success && result.State != "CLOSED") {
		return ErrNativeBusy
	}
	return s.applyNative(id, result, now)
}

func (s *Store) ReconcileNative(ctx context.Context, now time.Time) error {
	if s.native == nil {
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
 WHERE order_id=(SELECT order_id FROM native_attempts WHERE closed=0 AND next_check<=? AND busy_until<=? ORDER BY next_check LIMIT 1)
 RETURNING order_id,next_check`, now.Unix(), now.Unix(), now.Unix()).Scan(&id, &lease)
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
		result, queryErr := s.native.Query(ctx, id)
		m, a := s.native.Identity()
		reason := "query_unresolved"
		switch {
		case queryErr != nil:
		case result.Order != id || result.Merchant != m || result.AppID != a || result.Channel != payment.WeChat,
			result.State == "SUCCESS", result.State == "CLOSED", result.State == "REFUND", result.State == "PAYERROR":
			if err = s.applyNative(id, result, now); err != nil {
				return err
			}
			continue
		case now.Unix() < expiry:
			continue
		case result.State == "NOTPAY":
			reason = "close_unresolved"
			if s.native.Close(ctx, id) == nil {
				// A successful close request still needs independent confirmation.
				if now.Unix() <= expiry+86400 {
					continue
				}
				if confirmed, e := s.native.Query(ctx, id); e == nil && (confirmed.State == "CLOSED" || confirmed.State == "SUCCESS") {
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
func (s *Store) parkNative(id, reason string, lease int64, now time.Time) error {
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
func (s *Store) RecheckNative(account, id string, now time.Time) error {
	if s.native == nil {
		return ErrPaymentUnavailable
	}
	m, a := s.native.Identity()
	r, err := s.commerce.Exec("UPDATE native_attempts SET next_check=min(next_check,?) WHERE order_id=? AND closed=0 AND merchant=? AND app=? AND EXISTS(SELECT 1 FROM orders WHERE id=? AND account=? AND status='checking')", now.Unix(), id, m, a, id, account)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n != 1 {
		r, err = s.commerce.Exec("UPDATE native_audits SET due=? WHERE order_id=? AND EXISTS(SELECT 1 FROM orders JOIN native_attempts ON order_id=id WHERE id=? AND account=? AND merchant=? AND status='paid')", now.Unix(), id, id, account, m)
		if err != nil {
			return err
		}
		if count, _ := r.RowsAffected(); count != 1 {
			return ErrShopRequest
		}
	}
	return nil
}

func (s *Store) applyNative(id string, result payment.Settlement, now time.Time) error {
	return s.withCatalog(func(_ string, _ *Catalog) error {
		m, a := s.native.Identity()
		var account string
		var done bool
		err := s.commerce.QueryRow(`SELECT account,closed FROM orders JOIN native_attempts ON id=order_id WHERE id=? AND merchant=? AND app=?`, id, m, a).Scan(&account, &done)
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
			if result.Order != id || result.Merchant != m || result.AppID != a || result.Channel != payment.WeChat {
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
					o.Payment = &Payment{ID: result.Transaction, Channel: payment.WeChat, Amount: result.AmountFen, Currency: "CNY", PaidAt: result.PaidAt}
					o.Status, o.Fulfillment = "processing", "queued"
					err = s.transition(o, "captured", now)
				}
			} else if result.State == "CLOSED" {
				if now.Unix() >= o.Expires {
					o.Status = "expired"
				} else {
					o.Status = "cancelled"
				}
				err = s.transition(o, "wechat_closed", now)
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
