package license

import (
	"context"
	"crypto/ed25519"
	"errors"
	"github.com/sylvinus/agent-vm/internal/payment"
	"strings"
	"testing"
	"time"
)

type auditWX struct {
	wxFixture
	outage  bool
	queries int
}

func (w *auditWX) Query(_ context.Context, id string) (payment.Settlement, error) {
	w.queries++
	if w.outage {
		return payment.Settlement{}, errors.New("offline")
	}
	return w.result, nil
}
func TestNativeAmbiguousSettlement(t *testing.T) {
	for _, scenario := range []string{"late", "outage", "closeTimeout"} {
		t.Run(scenario, func(t *testing.T) {
			now := time.Now().Truncate(time.Second)
			_, key, _ := ed25519.GenerateKey(nil)
			s := NewStore(t.TempDir(), key)
			if err := s.OpenCommerce(); err != nil {
				t.Fatal(err)
			}
			defer s.CloseCommerce()
			w := &auditWX{}
			if err := s.EnableNative(w); err != nil {
				t.Fatal(err)
			}
			_, u, err := s.Register("review-buyer", "password1", strings.Repeat("c", 64), DeviceMeta{}, now)
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			orders, err := s.ShopOrders(u.ID, "create", "ccbox-7d", 1, now)
			if err != nil {
				t.Fatal(err)
			}
			o := orders[0]
			if _, err = s.NativeQR(ctx, u.ID, o.ID, now); err != nil {
				t.Fatal(err)
			}
			expiry := time.Unix(o.Expires, 0)
			if scenario == "closeTimeout" {
				w.closeErr = errors.New("offline")
				for _, x := range []time.Duration{time.Minute, 26 * time.Hour, 72 * time.Hour} {
					if err := s.ReconcileNative(ctx, expiry.Add(x)); x < 48*time.Hour && !errors.Is(err, ErrNativeBusy) {
						t.Fatal("unexpected close")
					}
				}
				var open int
				if err = s.commerce.QueryRow("SELECT count(*) FROM native_attempts WHERE closed=0").Scan(&open); err != nil {
					t.Fatal(err)
				}
				if open != 1 || w.queries != 2 {
					t.Fatalf("unresolved=%d queries=%d", open, w.queries)
				}
				if err = s.RecheckNative(u.ID, o.ID, expiry.Add(73*time.Hour)); err != nil {
					t.Fatal(err)
				}
				w.result.State = "CLOSED"
				if err = s.ReconcileNative(ctx, expiry.Add(73*time.Hour)); err != nil {
					t.Fatal(err)
				}
				row, err := s.order(u.ID, o.ID)
				if err != nil || row.Status != "expired" {
					t.Fatal(row, err)
				}
				return
			}
			w.result.Success = true
			w.result.State = "SUCCESS"
			w.result.Transaction = "test-paid"
			w.result.PaidAt = o.Expires - 5
			if scenario == "late" {
				rows, err := s.ShopOrders(u.ID, "create", "ccbox-7d", 1, expiry.Add(time.Second))
				if !errors.Is(err, ErrNativeBusy) {
					t.Fatal("duplicate checkout", err)
				}
				rows, err = s.ShopOrders(u.ID, "list", "", 0, expiry.Add(time.Second))
				if err != nil || len(rows) != 1 || rows[0].Status != "checking" {
					t.Fatal(rows, err)
				}
				if err = s.ReconcileNative(ctx, expiry.Add(5*time.Second)); err != nil {
					t.Fatal(err)
				}
				rows, err = s.ShopOrders(u.ID, "list", "", 0, expiry.Add(6*time.Second))
				if err != nil {
					t.Fatal(err)
				}
				if len(rows) != 1 || rows[0].Status != "paid" {
					t.Fatal(rows)
				}
				return
			}
			w.outage = true
			late := expiry.Add(25 * time.Hour)
			if err = s.ReconcileNative(ctx, late); !errors.Is(err, ErrNativeBusy) {
				t.Fatal(err)
			}
			w.outage = false
			err = s.NotifyNative(o.ID, "event_1", late.Add(time.Minute))
			if err != nil {
				t.Fatal(err)
			}
			queries := w.queries
			if err = s.ReconcileNative(ctx, late.Add(2*time.Minute)); err != nil {
				t.Fatal(err)
			}
			row, err := s.order(u.ID, o.ID)
			if err != nil {
				t.Fatal(err)
			}
			if row.Status != "paid" || w.queries != queries+1 || row.Payment == nil {
				t.Fatal(row, w.queries)
			}
			if err = s.NotifyNative(o.ID, "event_1", late.Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			if err = s.ReconcileNative(ctx, late.Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			user, err := s.User(u.ID, late.Add(time.Hour))
			if err != nil || user.Expires != row.Payment.GrantedUntil {
				t.Fatal("repeat grant", err)
			}
		})
	}
}

type auditReceipt struct {
	auditWX
	refund payment.RefundReceipt
}

func (w *auditReceipt) LookupRefund(context.Context, string) (payment.RefundReceipt, error) {
	return w.refund, nil
}

func TestNativeDailyReviewAndConfirmedRefund(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	_, key, _ := ed25519.GenerateKey(nil)
	dir := t.TempDir()
	w := &auditReceipt{}
	open := func() *Store {
		s := NewStore(dir, key)
		if err := s.OpenCommerce(); err != nil {
			t.Fatal(err)
		}
		if err := s.EnableNative(w); err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	defer func() { s.CloseCommerce() }()
	_, u, err := s.Register("receipt-buyer", "password1", strings.Repeat("d", 64), DeviceMeta{}, now)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rows, err := s.ShopOrders(u.ID, "create", "ccbox-7d", 1, now)
	if err != nil {
		t.Fatal(err)
	}
	id := rows[0].ID
	if _, err = s.NativeQR(ctx, u.ID, id, now); err != nil {
		t.Fatal(err)
	}
	w.result.Success = true
	w.result.State = "SUCCESS"
	w.result.Transaction = "wx-test"
	w.result.PaidAt = now.Unix()
	if err = s.ReconcileNative(ctx, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err = s.changeUser(u.ID, now, func(_ *ledger, a *userRecord) (bool, error) {
		a.extend(now, 30*86400, SourceCode, "renew", "")
		return true, nil
	}); err != nil {
		t.Fatal(err)
	}
	late := now.Add(25 * time.Hour)
	if err = s.AuditNative(ctx, late); err != nil || w.queries != 2 {
		t.Fatal(err, w.queries)
	}
	w.result.State = "REFUND"
	w.result.Success = false
	if err = s.RecheckNative(u.ID, id, late); err != nil {
		t.Fatal(err)
	}
	if err = s.AuditNative(ctx, late); !errors.Is(err, ErrNativeBusy) {
		t.Fatal(err)
	}
	found, n, err := s.AdminOrders("", "discrepancy", 0, late)
	if err != nil || n != 1 || found[0].ReconcileIssue != "refund_check" {
		t.Fatal(n, err)
	}
	record := func() error { return s.RecordNativeRefund(ctx, u.ID, id, "R1", late) }
	w.refund = payment.RefundReceipt{Order: id, Transaction: "wx-test", Number: "R1", ID: "123", Status: "SUCCESS", Total: 3900, Amount: 3900, Currency: "CNY", Completed: late.Unix()}
	original := w.refund
	for _, change := range []func(*payment.RefundReceipt){
		func(r *payment.RefundReceipt) { r.Amount-- }, func(r *payment.RefundReceipt) { r.Transaction = "other" }, func(r *payment.RefundReceipt) { r.Currency = "USD" }, func(r *payment.RefundReceipt) { r.Status = "PROCESSING" }, func(r *payment.RefundReceipt) { r.Order = "other" }, func(r *payment.RefundReceipt) { r.Number = "R2" }} {
		change(&w.refund)
		if record() == nil {
			t.Fatal("unverified refund")
		}
		w.refund = original
	}
	before, err := s.User(u.ID, late)
	if err != nil || before.Expires != now.Add(time.Minute+37*24*time.Hour).Unix() {
		t.Fatal(before.Expires, err)
	}
	// Fail the second durable write, then retry after restarting.
	if _, err = s.commerce.Exec("CREATE TRIGGER failRefund BEFORE UPDATE ON orders WHEN NEW.status='refunded' BEGIN SELECT RAISE(ABORT,'simulated interruption'); END"); err != nil {
		t.Fatal(err)
	}
	if record() == nil {
		t.Fatal("missing interruption")
	}
	s.CloseCommerce()
	s = open()
	if _, err = s.commerce.Exec("DROP TRIGGER failRefund"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = record(); err != nil {
			t.Fatal(err)
		}
	}
	after, err := s.User(u.ID, late)
	if err != nil || after.Expires != late.Add(30*24*time.Hour).Unix() {
		t.Fatal(after.Expires, err)
	}
	row, err := s.order(u.ID, id)
	if err != nil || row.Status != "refunded" || row.Payment.RefundFen != 3900 {
		t.Fatal(row, err)
	}
	report, err := s.CommerceStats(late)
	if err != nil || report.Refunds != 3900 || report.Unmatched != 0 {
		t.Fatal(report, err)
	}
}
