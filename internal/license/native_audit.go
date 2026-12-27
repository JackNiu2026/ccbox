package license

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"time"

	"github.com/sylvinus/agent-vm/internal/payment"
)

// Re-query settled transactions independently from the hot prepay queue.
// The identity recorded at checkout is authoritative across AppID rotation.
func (s Provider) AuditNative(ctx context.Context, now time.Time) error {
	if s.gateway == nil {
		return ErrPaymentUnavailable
	}
	m, _ := s.gateway.Identity()
	var delayed error
	for range 4 {
		if err := ctx.Err(); err != nil {
			return err
		}
		var id, account, app string
		err := s.commerce.QueryRow(`UPDATE native_audits SET due=? WHERE order_id=(
 SELECT a.order_id FROM native_audits a JOIN orders o ON o.id=a.order_id JOIN native_attempts n ON n.order_id=o.id
 WHERE a.due<=? AND o.status='paid' AND n.merchant=? AND n.channel=? ORDER BY a.due LIMIT 1) RETURNING order_id`, now.Unix()+3600, now.Unix(), m, s.channel).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return delayed
		}
		if err != nil {
			return err
		}
		if err = s.commerce.QueryRow("SELECT account,app FROM orders JOIN native_attempts ON id=order_id WHERE id=?", id).Scan(&account, &app); err != nil {
			return err
		}
		o, err := s.order(account, id)
		if err != nil {
			return err
		}
		if o.Status != "paid" {
			continue
		}
		if o.Payment == nil || o.Payment.Channel != s.channel {
			return ErrShopData
		}
		if s.channel == payment.Alipay {
			var number string
			if err = s.commerce.QueryRow("SELECT coalesce(refund_no,'') FROM native_audits WHERE order_id=?", id).Scan(&number); err != nil {
				return err
			}
			if number != "" {
				if err = s.RecordNativeRefund(ctx, account, id, number, now); err != nil {
					delayed = err
				}
				continue
			}
		}
		result, err := s.gateway.Query(ctx, id)
		issue := ""
		due := now.Unix() + 86400
		switch {
		case err != nil:
			issue = "query_failed"
			due = now.Unix() + 3600
		case result.Merchant != m || result.AppID != app || result.Order != id || result.Channel != s.channel || result.Transaction != o.Payment.ID || result.Currency != "CNY" || result.AmountFen != o.Payment.Amount:
			issue = "receipt_mismatch"
		case result.State == "REFUND":
			issue = "refund_check"
		case result.State != "SUCCESS" || !result.Success || result.PaidAt != o.Payment.PaidAt:
			issue = "receipt_mismatch"
		}
		if issue != "" {
			delayed = ErrNativeBusy
		}
		// A concurrent refund, a prior discrepancy, or a manual wake must not be lost.
		_, err = s.commerce.Exec(`UPDATE native_audits SET due=min(?,CASE WHEN due=? THEN ? ELSE due END),checked=?,
 issue=CASE WHEN refund_no IS NOT NULL THEN issue WHEN ?='query_failed' AND issue<>'' THEN issue ELSE ? END
 WHERE order_id=? AND EXISTS(SELECT 1 FROM orders WHERE id=? AND status='paid')`, due, now.Unix()+3600, due, now.Unix(), issue, issue, id, id)
		if err != nil {
			return err
		}
	}
	return delayed
}

var refundNumber = regexp.MustCompile("^[a-zA-Z0-9_|*@-]{1,64}$")

// RecordNativeRefund never sends money. An owner supplies the merchant refund
// number from the provider, and the SDK verifies an independent signed lookup.
func (s Provider) RecordNativeRefund(ctx context.Context, account, id, number string, now time.Time) error {
	lookup, ok := s.gateway.(payment.RefundLookup)
	byOrder, ali := s.gateway.(payment.OrderRefundLookup)
	if (!ok && !ali) || s.sandbox || !refundNumber.MatchString(number) {
		return ErrShopRequest
	}
	m, _ := s.gateway.Identity()
	var merchant string
	if err := s.commerce.QueryRow("SELECT merchant FROM native_attempts JOIN orders ON order_id=id WHERE id=? AND account=? AND status IN ('paid','refunded')", id, account).Scan(&merchant); err != nil || m != merchant {
		return ErrShopRequest
	}
	var receipt payment.RefundReceipt
	var err error
	if ali {
		receipt, err = byOrder.OrderRefund(ctx, id, number)
	} else {
		receipt, err = lookup.LookupRefund(ctx, number)
	}
	if err != nil {
		return ErrNativeBusy
	}
	return s.withCatalog(func(_ string, _ *Catalog) error {
		o, err := s.order(account, id)
		if err != nil {
			return err
		}
		p := o.Payment
		if p == nil || p.Channel != s.channel || !licenseSKU(o.Product) || p.Amount != o.Product.Price || p.Currency != "CNY" ||
			receipt.Order != id || receipt.ID == "" || receipt.Transaction != p.ID || receipt.Number != number || receipt.Status != "SUCCESS" ||
			receipt.Currency != "CNY" || receipt.Total != int64(p.Amount) || receipt.Amount != receipt.Total ||
			receipt.Completed < p.PaidAt || receipt.Completed > now.Unix()+300 {
			return ErrShopRequest
		}
		if o.Status != "paid" && o.Status != "refunded" {
			return ErrShopRequest
		}
		// Reserve the unique receipt before touching the ledger. Retry the SAME
		// number after a crash between the two durable writes.
		res, err := s.commerce.Exec(`UPDATE native_audits SET refund_no=?,refund_id=?,issue=CASE WHEN ?='paid' THEN 'refund_check' ELSE '' END
 WHERE order_id=? AND (refund_no IS NULL OR (refund_no=? AND (refund_id IS NULL OR refund_id=?)))`, number, receipt.ID, o.Status, id, number, receipt.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return ErrShopRequest
		}
		if o.Status == "refunded" {
			return nil
		}
		_, err = s.changeUser(account, now, func(state *ledger, u *userRecord) (bool, error) {
			rec, ok := state.Purchases[id]
			if !ok || rec.Account != account || rec.Product != o.Product || rec.Receipt.ID != p.ID || rec.Receipt.GrantedUntil != p.GrantedUntil || rec.Receipt.Amount != p.Amount {
				return false, ErrShopData
			}
			if rec.Receipt.RefundedAt != 0 {
				o.Payment = &rec.Receipt
				return false, nil
			}
			// Positive extensions after this purchase must survive. If an operator
			// shortened the term or the history was truncated, fail closed for review.
			remaining := max(int64(0), p.GrantedUntil-max(now.Unix(), rec.PreviousExpiry))
			if remaining > int64(o.Product.Days)*86400 {
				return false, ErrShopData
			}
			if remaining > 0 {
				found := false
				expected := p.GrantedUntil
				for _, e := range u.Events {
					if !found {
						found = e.Ref == id && e.Source == SourceShop && e.Expires == expected
						continue
					}
					if e.Seconds < 0 || e.Expires != expected+e.Seconds {
						return false, ErrShopRequest
					}
					expected = e.Expires
				}
				if !found || u.Expires != expected {
					return false, ErrShopRequest
				}
				u.extend(now, -remaining, SourceShop, id, "全额退款核销")
			}
			p.RefundedAt, p.RefundFen = receipt.Completed, p.Amount
			rec.Receipt = *p
			state.Purchases[id] = rec
			return true, nil
		})
		if err != nil {
			return err
		}
		o.Status, o.AfterSale, o.Fulfillment = "refunded", "refunded", "reversed"
		return s.transition(o, "refunded", now)
	})
}

// RefundAlipay is owner-only. Reserve one stable request number before any
// network I/O. The audit worker may verify but never initiate a transfer.
func (s *Store) RefundAlipay(ctx context.Context, account, id string, amount int, now time.Time) error {
	p := s.Provider(payment.Alipay)
	api, ok := p.gateway.(payment.Refunder)
	if !ok || s.sandbox || amount <= 0 {
		return ErrPaymentUnavailable
	}
	merchant, app := p.gateway.Identity()
	number := "CCB" + id
	var txn string
	var recorded, retry, confirmed bool
	err := s.withCatalog(func(_ string, _ *Catalog) error {
		o, e := s.order(account, id)
		if e != nil {
			return e
		}
		if !licenseSKU(o.Product) || o.Payment == nil || o.Payment.Channel != payment.Alipay || o.Product.Price != amount || o.Payment.Amount != amount || o.Payment.Currency != "CNY" {
			return ErrShopRequest
		}
		if o.Status == "refunded" {
			recorded = true
			return nil
		}
		if o.Status != "paid" {
			return ErrShopRequest
		}
		txn = o.Payment.ID
		if e = s.commerce.QueryRow("SELECT refund_no IS NOT NULL, refund_id IS NOT NULL FROM native_audits WHERE order_id=?", id).Scan(&retry, &confirmed); e != nil {
			return e
		}
		r, e := s.commerce.Exec(`UPDATE native_audits SET issue='refund_check',refund_no=?,due=?
 WHERE order_id=? AND (refund_no IS NULL OR refund_no=?) AND EXISTS(SELECT 1 FROM native_attempts WHERE order_id=? AND merchant=? AND app=? AND channel='alipay')`, number, now.Unix()+60, id, number, id, merchant, app)
		if e != nil {
			return e
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return ErrShopRequest
		}
		return nil
	})
	if err != nil || recorded {
		return err
	}
	// A timeout can hide success. Never change the number for a retry.
	if retry {
		// A confirmed transfer with a local entitlement conflict must not
		// trigger another transfer. Only a missing/unknown receipt is retried.
		if err := p.RecordNativeRefund(ctx, account, id, number, time.Now()); confirmed || !errors.Is(err, ErrNativeBusy) {
			return err
		}
	}
	sendErr := api.Refund(ctx, txn, number, amount)
	// A verified receipt wins even if the submission response was lost.
	err = p.RecordNativeRefund(ctx, account, id, number, time.Now())
	if err == nil {
		return nil
	}
	if !errors.Is(err, ErrNativeBusy) {
		return err
	}
	var reason payment.RefundFailure
	if !errors.As(sendErr, &reason) {
		return payment.RefundPending
	}
	_, e := s.commerce.Exec(`UPDATE native_audits SET issue=? WHERE order_id=? AND refund_no=? AND refund_id IS NULL AND EXISTS(SELECT 1 FROM orders WHERE id=? AND status='paid')`, string(reason), id, number, id)
	if e != nil {
		return e
	}
	return reason
}
