package license

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func TestCommerceResumeAfterLedgerWrite(t *testing.T) {
	s, _, err := NewPaymentSandbox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = s.OpenCommerce(); err != nil {
		t.Fatal(err)
	}
	defer s.CloseCommerce()
	now := time.Unix(1840000000, 0)
	device := strings.Repeat("2", 64)
	token, u, err := s.Register("retry-buyer", "password1", device, DeviceMeta{}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SetStorefront("ccbox-7d", true); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ShopOrders(u.ID, "create", "ccbox-7d", 1, now); !errors.Is(err, ErrPaymentUnavailable) {
		t.Fatal(err)
	}
	if err = s.SetStorefront("ccbox-7d", false); err != nil {
		t.Fatal(err)
	}
	orders, err := s.ShopOrders(u.ID, "create", "ccbox-7d", 1, now)
	if err != nil {
		t.Fatal(err)
	}
	id := orders[0].ID
	_, err = s.commerce.Exec("CREATE TRIGGER interrupt BEFORE UPDATE OF status ON orders WHEN NEW.status='paid' BEGIN SELECT RAISE(FAIL,'test interruption'); END")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.PayLicense(token, device, u.ID, id, "mock", now); err == nil || !strings.Contains(err.Error(), "test interruption") {
		t.Fatal(err)
	}
	if _, err = s.commerce.Exec("DROP TRIGGER interrupt"); err != nil {
		t.Fatal(err)
	}
	s.CloseCommerce()
	if err = s.OpenCommerce(); err != nil {
		t.Fatal(err)
	}
	orders, err = s.ShopOrders(u.ID, "list", "", 0, now)
	if err != nil || len(orders) != 1 || orders[0].Status != "paid" {
		t.Fatal(orders, err)
	}
	events, expiry, err := s.ServiceEvents(token, device, now)
	if err != nil || len(events) != 1 || expiry != now.Unix()+7*86400 || events[0].Ref != "" || events[0].Note != "" {
		t.Fatal(events, expiry, err)
	}
	if err = s.RequestRefund(token, device, u.ID, id, now); err != nil {
		t.Fatal(err)
	}
	code, err := s.IssueForDays(7)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.RedeemToAccount(token, device, code, now); err != nil {
		t.Fatal(err)
	}
	if err = s.ReviewRefund(u.ID, id, true, now); !errors.Is(err, ErrShopRequest) {
		t.Fatal(err)
	}
	if err = s.ReviewRefund(u.ID, id, false, now); err != nil {
		t.Fatal(err)
	}
	account, err := s.Account(token, device, now)
	if err != nil || account.Expires != now.Unix()+14*86400 {
		t.Fatal(account, err)
	}
}

func TestCommerceTwoWaysAndRefund(t *testing.T) {
	s, _, err := NewPaymentSandbox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = s.OpenCommerce(); err != nil {
		t.Fatal(err)
	}
	defer s.CloseCommerce()
	now := time.Unix(1840000000, 0)
	device := strings.Repeat("1", 64)
	token, u, err := s.Register("dual-buyer", "password1", device, DeviceMeta{}, now)
	if err != nil {
		t.Fatal(err)
	}
	code, err := s.IssueForDays(7)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.RedeemToAccount(token, device, code, now); err != nil {
		t.Fatal(err)
	}
	c, err := s.Catalog()
	if err != nil || c.Recommended != "ccbox-30d" {
		t.Fatal(c, err)
	}
	if err = s.SetStorefront("ccbox-7d", false); err != nil {
		t.Fatal(err)
	}
	if err = s.SetStorefront("fake", false); !errors.Is(err, ErrShopData) {
		t.Fatal(err)
	}
	orders, err := s.ShopOrders(u.ID, "create", "ccbox-30d", 1, now)
	if err != nil {
		t.Fatal(err)
	}
	id := orders[0].ID
	if err = s.PayLicense(token, device, u.ID, id, "mock", now); err != nil {
		t.Fatal(err)
	}
	if err = s.PayLicense(token, device, u.ID, id, "mock", now); err != nil {
		t.Fatal(err)
	}
	info, err := s.Account(token, device, now)
	if err != nil || info.Expires != now.Unix()+37*86400 {
		t.Fatal(info, err)
	}
	at := now.Add(17 * 24 * time.Hour)
	orders, err = s.ShopOrders(u.ID, "list", "", 0, at)
	if err != nil || orders[0].RefundEstimate(info.Expires, at) != 6600 || orders[0].RefundEstimate(info.Expires+86400, at) != 0 {
		t.Fatal("refund preview inconsistent", err)
	}
	if err = s.RequestRefund(token, device, u.ID, id, at); err != nil {
		t.Fatal(err)
	}
	rows, n, err := s.AdminOrders("", "review", 0, at)
	if err != nil || n != 1 || rows[0].Payment.RefundFen != 6600 {
		t.Fatal(rows, err)
	}
	if err = s.ReviewRefund(u.ID, id, true, at); err != nil {
		t.Fatal(err)
	}
	if err = s.ReviewRefund(u.ID, id, true, at); err != nil {
		t.Fatal(err)
	}
	info, err = s.Account(token, device, at)
	if err != nil || info.Expires != at.Unix() {
		t.Fatal(info, err)
	}
	stats, err := s.CommerceStats(at)
	if err != nil || stats.Sales != 9900 || stats.Refunds != 6600 || stats.Paid != 1 {
		t.Fatal(stats, err)
	}
	if _, err = s.RedeemToAccount(token, device, code, at); err == nil {
		t.Fatal("replayed code")
	}
}

func TestOrderMigration(t *testing.T) {
	s, _, err := NewPaymentSandbox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	buyer := strings.Repeat("b", 32)
	now := time.Now()
	orders := []Order{{ID: strings.Repeat("e", 24), Product: defaultProducts()[0], Created: now.Unix(), Status: "pending"}}
	err = s.withCatalog(func(dir string, _ *Catalog) error {
		return writeLedger(dir, filepath.Join(dir, buyer+".json"), orders)
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err = s.OpenCommerce(); err != nil {
			t.Fatal(err)
		}
		rows, n, err := s.AdminOrders("", "", 0, now)
		if err != nil || n != 1 || rows[0].ID != orders[0].ID {
			t.Fatal(rows, err)
		}
		if i == 0 {
			if _, err = s.ShopOrders(buyer, "cancel", orders[0].ID, 0, now); err != nil {
				t.Fatal(err)
			}
		} else if rows[0].Status != "cancelled" {
			t.Fatal("reimported stale order")
		}
		s.CloseCommerce()
	}
}

func TestOrderHistoryPreservesOlderCheckingOrder(t *testing.T) {
	s, _, err := NewPaymentSandbox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = s.OpenCommerce(); err != nil {
		t.Fatal(err)
	}
	defer s.CloseCommerce()
	tx, err := s.commerce.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	id := strings.Repeat("a", 32)
	for i := range 52 {
		status := "paid"
		if i == 0 {
			status = "checking"
		}
		if err = addOrder(tx, id, Order{ID: fmt.Sprint(i), Created: int64(i), Status: status}, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	orders, err := s.ShopOrders(id, "list", "", 0, t0)
	if err != nil || len(orders) != 51 || orders[49].ID != "2" || orders[50].ID != "0" {
		t.Fatal(len(orders), err)
	}
}

func TestCommittedOrderWithBrokenHistory(t *testing.T) {
	s, _, err := NewPaymentSandbox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = s.OpenCommerce(); err != nil {
		t.Fatal(err)
	}
	defer s.CloseCommerce()
	id := strings.Repeat("a", 32)
	// Simulate a failure when decoding the history after inserting the new order.
	if _, err = s.commerce.Exec("INSERT INTO orders(id,account,sku,created,expires,status,name,snapshot,amount) VALUES('old',?,'old',1,2,'expired','old','{',1)", id); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ShopOrders(id, "create", "ccbox-7d", 1, t0); !errors.Is(err, ErrOrderAccepted) {
		t.Fatal(err)
	}
	if _, err = s.ShopOrders(id, "list", "", 0, t0); err == nil || errors.Is(err, ErrOrderAccepted) {
		t.Fatal("list reported mutation", err)
	}
	var count int
	if err = s.commerce.QueryRow("SELECT count(*) FROM orders WHERE account=? AND status='pending'", id).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
}
