package license

import (
	"crypto/ed25519"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSandboxCheckout(t *testing.T) {
	s, _, err := NewPaymentSandbox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	if err = s.OpenCommerce(); err != nil {
		t.Fatal(err)
	}
	defer s.CloseCommerce()
	device := strings.Repeat("a", 64)
	token, user, err := s.Register("pay-buyer", "password1", device, DeviceMeta{}, now)
	if err != nil {
		t.Fatal(err)
	}
	other, otherUser, err := s.Register("pay-other", "password1", device, DeviceMeta{}, now)
	if err != nil {
		t.Fatal(err)
	}
	purchase := func(id, channel string, at time.Time) error {
		return s.PayLicense(token, device, user.ID, id, channel, at)
	}
	create := func(p Product, at time.Time) Order {
		t.Helper()
		orders, err := s.ShopOrders(user.ID, "create", p.ID, p.Revision, at)
		if err != nil {
			t.Fatal(err)
		}
		return orders[0]
	}
	plans := defaultProducts()
	first := create(plans[0], now)
	for _, channel := range []string{"wechat", "alipay", "", "unknown"} {
		if !errors.Is(purchase(first.ID, channel, now), ErrPaymentUnavailable) {
			t.Fatal(channel)
		}
	}
	if err := s.PayLicense(other, device, otherUser.ID, first.ID, "mock", now); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := s.PayLicense(other, device, user.ID, first.ID, "mock", now); err == nil {
		t.Fatal("account substitution")
	}
	if err := purchase(first.ID, "mock", now.Add(OrderLifetime)); !errors.Is(err, ErrShopRequest) {
		t.Fatal("expired", err)
	}
	if _, err = s.ShopOrders(user.ID, "cancel", first.ID, 0, now); err != nil {
		t.Fatal(err)
	}
	if err := purchase(first.ID, "mock", now); !errors.Is(err, ErrShopRequest) {
		t.Fatal("cancelled", err)
	}
	first = create(plans[0], now)
	priceEdit := plans[0]
	priceEdit.Price = 850
	if _, _, err := s.SaveProduct(priceEdit, nil); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := purchase(first.ID, "mock", now); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	check := func(days int) {
		t.Helper()
		grant, info, err := s.AccountGrant(token, device, now)
		if err != nil || grant == "" || info.Expires != now.Unix()+int64(days)*86400 {
			t.Fatal(info, err)
		}
	}
	check(7)
	if _, err := s.ShopOrders(user.ID, "cancel", first.ID, 0, now); !errors.Is(err, ErrShopRequest) {
		t.Fatal(err)
	}
	orders, err := s.ShopOrders(user.ID, "list", "", 0, now.Add(time.Hour))
	if err != nil || orders[0].Status != "paid" || orders[0].Payment == nil || orders[0].Payment.Amount != 3900 || orders[0].Payment.Channel != "mock" {
		t.Fatal(orders, err)
	}
	second := create(plans[1], now)
	if err := purchase(second.ID, "mock", now); err != nil {
		t.Fatal(err)
	}
	check(37)
	// Even after the displayed event history has rotated, an old receipt
	// must continue to prevent replay.
	if _, err := s.changeUser(user.ID, now, func(_ *ledger, u *userRecord) (bool, error) {
		for range maxEvents {
			u.record(EntitlementEvent{Time: now.Unix(), Source: SourceAdmin, Expires: u.Expires})
		}
		return true, nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := purchase(first.ID, "mock", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	check(37)
	rows, total, err := s.AdminOrders("", "paid", 0, now.Add(time.Hour))
	if err != nil || total != 2 || rows[0].Payment.ID == rows[1].Payment.ID {
		t.Fatal(rows, err)
	}
	if _, err := s.Account(other, device, now); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.AccountGrant(other, device, now); !errors.Is(err, ErrNoEntitlement) {
		t.Fatal(err)
	}
	if err := s.RequestRefund(token, device, user.ID, first.ID, now); !errors.Is(err, ErrShopRequest) {
		t.Fatal("older purchase must be reviewed", err)
	}
	if err := s.RequestRefund(other, device, otherUser.ID, second.ID, now); !errors.Is(err, ErrNotFound) {
		t.Fatal("wrong owner", err)
	}
	if err := s.RequestRefund(token, device, user.ID, second.ID, now); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := s.ReviewRefund(user.ID, second.ID, true, now); err != nil {
			t.Fatal(err)
		}
		check(7)
	}
	if err := purchase(second.ID, "mock", now); !errors.Is(err, ErrShopRequest) {
		t.Fatal("paid refunded order again", err)
	}
	rows, total, err = s.AdminOrders("mock_"+second.ID, "refunded", 0, now)
	if err != nil || total != 1 || rows[0].Payment.RefundedAt == 0 {
		t.Fatal(rows, err)
	}
	_, own, err := s.SaveProduct(Product{Name: "other", Category: "licenses", Kind: OwnProduct, Enabled: true, Price: 999}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := purchase(create(own, now).ID, "mock", now); err != nil {
		t.Fatal("mock delivery", err)
	}
	check(7)
}

func TestProductionPaymentDisabled(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(nil)
	store := NewStore(t.TempDir(), key)
	if store.MockPayments() {
		t.Fatal("mock in ordinary store")
	}
	for _, c := range []string{"mock", "wechat", "alipay"} {
		if err := store.PayLicense("", "", "", "", c, time.Now()); !errors.Is(err, ErrPaymentUnavailable) {
			t.Fatal(c, err)
		}
	}
}
