package license

import (
	"context"
	"crypto/ed25519"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/sylvinus/agent-vm/internal/payment"
)

type wxFixture struct {
	result   payment.Settlement
	creates  int
	closeErr error
}

func (w *wxFixture) Identity() (string, string) { return "merchant", "app" }
func (w *wxFixture) Create(_ context.Context, i payment.Intent) (payment.Checkout, error) {
	w.creates++
	w.result = payment.Settlement{Channel: payment.WeChat, Merchant: i.Merchant, AppID: "app", Currency: "CNY", Order: i.Order, AmountFen: i.AmountFen, State: "NOTPAY"}
	return payment.Checkout{QRCodeURL: "weixin://wxpay/bizpayurl?pr=test"}, nil
}
func (w *wxFixture) Query(context.Context, string) (payment.Settlement, error) { return w.result, nil }
func (w *wxFixture) Close(context.Context, string) error {
	if w.closeErr == nil {
		w.result.State = "CLOSED"
	}
	return w.closeErr
}

func TestNativeOrderRecovery(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	_, key, _ := ed25519.GenerateKey(nil)
	dir := t.TempDir()
	w := &wxFixture{}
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
	device := strings.Repeat("e", 64)
	token, u, err := s.Register("native-buyer", "password1", device, DeviceMeta{}, now)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	buy := func(sku string) Order {
		rows, err := s.ShopOrders(u.ID, "create", sku, 1, now)
		if err != nil {
			t.Fatal(err)
		}
		var o Order
		for _, row := range rows {
			if row.Status == "pending" && row.Product.ID == sku {
				o = row
			}
		}
		if _, err = s.NativeQR(ctx, "another", o.ID, now); err == nil {
			t.Fatal("wrong buyer")
		}
		if err = s.PayLicense(token, device, u.ID, o.ID, "mock", now); !errors.Is(err, ErrPaymentUnavailable) {
			t.Fatal(err)
		}
		for range 2 {
			if qr, err := s.NativeQR(ctx, u.ID, o.ID, now); err != nil || qr == "" {
				t.Fatal(qr, err)
			}
		}
		if _, err = s.ShopOrders(u.ID, "cancel", o.ID, 0, now); err == nil {
			t.Fatal("bypassed remote close")
		}
		return o
	}
	for n, sku := range []string{"ccbox-7d", "ccbox-30d"} {
		o := buy(sku)
		if w.creates != n+1 {
			t.Fatal("QR not reused")
		}
		w.result.State = "SUCCESS"
		w.result.Success = true
		w.result.Transaction = "txn" + o.ID
		w.result.PaidAt = now.Unix()
		if err := s.NotifyNative(o.ID, "evt"+o.ID, now); err != nil {
			t.Fatal(err)
		}
		s.CloseCommerce()
		s = open()
		for range 2 {
			if err := s.NotifyNative(o.ID, "evt"+o.ID, now); err != nil {
				t.Fatal(err)
			}
			if err := s.ReconcileNative(ctx, now); err != nil {
				t.Fatal(err)
			}
		}
		user, err := s.User(u.ID, now)
		if err != nil || user.Expires != now.Add(time.Duration([]int{7, 37}[n])*24*time.Hour).Unix() {
			t.Fatal(user.Expires, err)
		}
	}
	o := buy("ccbox-7d")
	w.result.State = "SUCCESS"
	w.result.Success = true
	w.result.Transaction = "mismatch"
	w.result.AmountFen = 1
	w.result.PaidAt = now.Unix()
	if err = s.NotifyNative(o.ID, "evt"+o.ID, now); err != nil {
		t.Fatal(err)
	}
	if err = s.ReconcileNative(ctx, now); err != nil {
		t.Fatal(err)
	}
	review, err := s.order(u.ID, o.ID)
	if err != nil || review.Status != "exception" {
		t.Fatal(review, err)
	}
	user, _ := s.User(u.ID, now)
	if user.Expires != now.Add(37*24*time.Hour).Unix() {
		t.Fatal("invalid grant")
	}
	o = buy("ccbox-7d")
	w.closeErr = errors.New("timeout")
	if err = s.CancelNative(ctx, u.ID, o.ID, now); err == nil {
		t.Fatal("cancelled despite ambiguous result")
	}
	w.closeErr = nil
	if err = s.CancelNative(ctx, u.ID, o.ID, now); err != nil {
		t.Fatal(err)
	}
	cancelled, _ := s.order(u.ID, o.ID)
	if cancelled.Status != "cancelled" {
		t.Fatal(cancelled)
	}
	// No notification. The provider accepted the payment before expiry,
	// but the client and worker were offline until after expiry.
	o = buy("ccbox-30d")
	w.result.Success = true
	w.result.State = "SUCCESS"
	w.result.Transaction = "delayed"
	w.result.PaidAt = o.Expires - 1
	late := time.Unix(o.Expires+60, 0)
	if err = s.SetStorefront("ccbox-7d", true); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ShopOrders(u.ID, "list", "", 0, late); err != nil {
		t.Fatal(err)
	}
	if err = s.ReconcileNative(ctx, late); err != nil {
		t.Fatal(err)
	}
	recovered, _ := s.order(u.ID, o.ID)
	if recovered.Status != "paid" {
		t.Fatal("late notification lost", recovered)
	}
	if err = s.SetStorefront("ccbox-7d", false); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []string{"duplicate-txn", "wrong-app", "late-payment", "wrong-merchant", "wrong-currency", "empty-app-paid", "empty-app-after-qr"} {
		o = buy("ccbox-7d")
		w.result.State = "SUCCESS"
		w.result.Success = true
		w.result.Transaction = tc
		w.result.PaidAt = now.Unix()
		switch tc {
		case "duplicate-txn":
			w.result.Transaction = "delayed"
		case "wrong-app":
			w.result.AppID = "other"
		case "empty-app-paid":
			w.result.AppID = ""
		case "empty-app-after-qr":
			w.result.AppID, w.result.State, w.result.Transaction = "", "CLOSED", ""
			w.result.Success, w.result.PaidAt = false, 0
		case "late-payment":
			w.result.PaidAt = o.Expires
		case "wrong-merchant":
			w.result.Merchant = "elsewhere"
		case "wrong-currency":
			w.result.Currency = "USD"
		}
		if err = s.ReconcileNative(ctx, late); err != nil {
			t.Fatal(err)
		}
		row, err := s.order(u.ID, o.ID)
		if err != nil || row.Status != "exception" || row.Payment != nil {
			t.Fatal(tc, row, err)
		}
	}
	user, _ = s.User(u.ID, late)
	if user.Expires != now.Add(67*24*time.Hour).Unix() {
		t.Fatal("incorrect recovery expiry", user.Expires)
	}

}
