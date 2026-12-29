package license

import (
	"context"
	"crypto/ed25519"
	"github.com/sylvinus/agent-vm/internal/payment"
	"strings"
	"testing"
	"time"
)

type aliTestGateway struct{ auditWX }

type deniedWeChat struct{ wxFixture }

func (*deniedWeChat) Create(context.Context, payment.Intent) (payment.Checkout, error) {
	return payment.Checkout{}, ErrWeChatUnavailable
}

func TestWeChatRefusalAllowsAlipayOnSameOrder(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	_, key, _ := ed25519.GenerateKey(nil)
	ctx := context.Background()
	s := NewStore(t.TempDir(), key)
	if err := s.OpenCommerce(); err != nil {
		t.Fatal(err)
	}
	defer s.CloseCommerce()
	if s.EnableNative(&deniedWeChat{}) != nil || s.EnableProvider(payment.Alipay, &aliTestGateway{}) != nil {
		t.Fatal("enable payment channels")
	}
	_, u, err := s.Register("switch-buyer", "password1", strings.Repeat("e", 64), DeviceMeta{}, now)
	if err != nil {
		t.Fatal(err)
	}
	items, err := s.ShopOrders(u.ID, "create", "ccbox-7d", 1, now)
	if err != nil || len(items) != 1 {
		t.Fatal(err)
	}
	id := items[0].ID
	if _, err = s.NativeQR(ctx, u.ID, id, now); err != ErrWeChatUnavailable {
		t.Fatal(err)
	}
	if _, err = s.Provider(payment.Alipay).NativeQR(ctx, u.ID, id, now); err != nil {
		t.Fatal(err)
	}
	if _, err = s.NativeQR(ctx, u.ID, id, now); err != ErrPaymentUnavailable {
		t.Fatal("cannot replace an issued cashier", err)
	}
	items, err = s.ShopOrders(u.ID, "list", "", 0, now)
	if err != nil || len(items) != 1 || items[0].ID != id || items[0].PayChannel != payment.Alipay || items[0].Payment != nil {
		t.Fatal("wrong channel, duplicate order or unexpected payment", err)
	}
}

func (g *aliTestGateway) Create(_ context.Context, i payment.Intent) (payment.Checkout, error) {
	g.result = payment.Settlement{Channel: payment.Alipay, AppID: "app", Merchant: i.Merchant, Order: i.Order, Currency: "CNY", AmountFen: i.AmountFen, State: "NOTPAY"}
	return payment.Checkout{CashierURL: "https://example.invalid"}, nil
}

func TestAlipayAndWeChatIsolation(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	_, key, _ := ed25519.GenerateKey(nil)
	ctx := context.Background()
	dir := t.TempDir()
	s := NewStore(dir, key)
	a, w := &aliTestGateway{}, &auditWX{}
	open := func() {
		if err := s.OpenCommerce(); err != nil {
			t.Fatal(err)
		}
		if s.EnableNative(w) != nil || s.EnableProvider(payment.Alipay, a) != nil {
			t.Fatal("coexistence")
		}
	}
	open()
	defer func() { s.CloseCommerce() }()
	_, u, e := s.Register("gateway-buyer", "password1", strings.Repeat("e", 64), DeviceMeta{}, now)
	if e != nil {
		t.Fatal(e)
	}
	items, e := s.ShopOrders(u.ID, "create", "ccbox-30d", 1, now)
	if e != nil {
		t.Fatal(e)
	}
	id := items[0].ID
	if _, e = s.Provider(payment.Alipay).NativeQR(ctx, u.ID, id, now); e != nil {
		t.Fatal(e)
	}
	if _, e = s.NativeQR(ctx, u.ID, id, now); e == nil {
		t.Fatal("changed channel")
	}
	if s.NotifyNative(id, "wx", now) == nil {
		t.Fatal("wrong callback")
	}
	s.CloseCommerce()
	s = NewStore(dir, key)
	open()
	if e = s.ReconcileNative(ctx, now.Add(time.Minute)); e != nil || w.queries != 0 {
		t.Fatal("wrong queue")
	}
	a.result.State = "SUCCESS"
	a.result.PaidAt = now.Unix()
	a.result.Success = true
	a.result.Transaction = "txn"
	lane := s.Provider(payment.Alipay)
	if e = lane.ReconcileNative(ctx, now.Add(time.Minute)); e != nil {
		t.Fatal(e)
	}
	items, e = s.ShopOrders(u.ID, "list", "", 0, now.Add(time.Minute))
	if e != nil || items[0].Status != "paid" || items[0].Payment.Amount != 9900 {
		t.Fatal("missing payment")
	}
	bills, e := s.AlipayDay(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()))
	if e != nil || len(bills) != 1 || bills[0].Order != id || bills[0].Amount != 9900 {
		t.Fatal("bill mismatch", e)
	}
	if e = s.AuditNative(ctx, now.Add(25*time.Hour)); e != nil || w.queries != 0 {
		t.Fatal("wrong audit queue")
	}
	if e = lane.AuditNative(ctx, now.Add(25*time.Hour)); e != nil {
		t.Fatal(e)
	}
	items, e = s.ShopOrders(u.ID, "create", "ccbox-7d", 1, now.Add(time.Minute))
	if e != nil {
		t.Fatal(e)
	}
	id = items[0].ID
	if _, e = lane.NativeQR(ctx, u.ID, id, now.Add(time.Minute)); e != nil {
		t.Fatal(e)
	}
	a.result.State = "MISSING"
	a.closeErr = context.DeadlineExceeded
	if e = s.CancelNative(ctx, u.ID, id, now.Add(2*time.Minute)); e != ErrAlipayCancelPending {
		t.Fatal("unexpected cancellation result", e)
	}
	expiry := time.Unix(items[0].Expires, 0)
	if e = lane.ReconcileNative(ctx, expiry); e != ErrNativeBusy {
		t.Fatal("expected deferred reconciliation at expiry", e)
	}
	items, e = s.ShopOrders(u.ID, "list", "", 0, expiry)
	if e != nil || items[0].Status != "checking" || items[0].Payment != nil {
		t.Fatal("missing trade must stay under review during grace period", e)
	}
	afterGrace := expiry.Add(5 * time.Minute)
	if e = lane.ReconcileNative(ctx, afterGrace); e != nil {
		t.Fatal(e)
	}
	items, e = s.ShopOrders(u.ID, "list", "", 0, afterGrace)
	if e != nil || items[0].Status != "expired" || items[0].Payment != nil {
		t.Fatal("unopened web page must expire")
	}
}
