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
func (s *Store) AuditNative(ctx context.Context, now time.Time) error {
	if s.native == nil {
		return ErrPaymentUnavailable
	}
	m, _ := s.native.Identity()
	var delayed error
	for range 4 {
		if err := ctx.Err(); err != nil {
			return err
		}
		var id, account, app string
		err := s.commerce.QueryRow(`UPDATE native_audits SET due=? WHERE order_id=(
 SELECT a.order_id FROM native_audits a JOIN orders o ON o.id=a.order_id JOIN native_attempts n ON n.order_id=o.id
 WHERE a.due<=? AND o.status='paid' AND n.merchant=? ORDER BY a.due LIMIT 1) RETURNING order_id`, now.Unix()+3600, now.Unix(), m).Scan(&id)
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
		if o.Payment == nil || o.Payment.Channel != payment.WeChat {
			return ErrShopData
		}
		result, err := s.native.Query(ctx, id)
		issue := ""
		due := now.Unix() + 86400
		switch {
		case err != nil:
			issue = "query_failed"
			due = now.Unix() + 3600
		case result.Merchant != m || result.AppID != app || result.Order != id || result.Channel != payment.WeChat || result.Transaction != o.Payment.ID || result.Currency != "CNY" || result.AmountFen != o.Payment.Amount:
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
 issue=CASE WHEN refund_no IS NOT NULL THEN 'refund_check' WHEN ?='query_failed' AND issue<>'' THEN issue ELSE ? END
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
func (s *Store) RecordNativeRefund(ctx context.Context, account, id, number string, now time.Time) error {
	lookup, ok := s.native.(payment.RefundLookup)
	if !ok || s.sandbox || !refundNumber.MatchString(number) {
		return ErrShopRequest
	}
	m, _ := s.native.Identity()
	var merchant string
	if err := s.commerce.QueryRow("SELECT merchant FROM native_attempts JOIN orders ON order_id=id WHERE id=? AND account=? AND status IN ('paid','refunded')", id, account).Scan(&merchant); err != nil || m != merchant {
		return ErrShopRequest
	}
	receipt, err := lookup.LookupRefund(ctx, number)
	if err != nil {
		return ErrNativeBusy
	}
	return s.withCatalog(func(_ string, _ *Catalog) error {
		o, err := s.order(account, id)
		if err != nil {
			return err
		}
		p := o.Payment
		if p == nil || p.Channel != payment.WeChat || !licenseSKU(o.Product) || p.Amount != o.Product.Price || p.Currency != "CNY" ||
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
 WHERE order_id=? AND (refund_no IS NULL OR (refund_no=? AND refund_id=?))`, number, receipt.ID, o.Status, id, number, receipt.ID)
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
				u.extend(now, -remaining, SourceShop, id, "微信全额退款核销")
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
