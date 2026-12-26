package license

import (
	"crypto/ed25519"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProductionRejectsSandboxData(t *testing.T) {
	s, _, err := NewPaymentSandbox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = s.OpenCommerce(); err != nil {
		t.Fatal(err)
	}
	if _, err = s.IssueForDays(7); err != nil {
		t.Fatal(err)
	}
	s.CloseCommerce()
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	prod := NewStore(s.dir, key)
	if err = prod.OpenCommerce(); !errors.Is(err, errCommerceMode) {
		prod.CloseCommerce()
		t.Errorf("production mode check for SQLite: %v", err)
	}
	if _, err = prod.IssueForDays(30); !errors.Is(err, errCommerceMode) {
		t.Errorf("production mode check for ledger: %v", err)
	}
}

func TestProductionRejectsUnmarkedLegacyMockReceipts(t *testing.T) {
	dir := t.TempDir()
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	s := NewStore(dir, key)
	if err = s.OpenCommerce(); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err = s.update(func(l *ledger) (bool, error) {
		l.Purchases = map[string]purchaseRecord{"test": {Receipt: Payment{Channel: "mock"}}}
		return true, nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.commerce.Exec("INSERT INTO orders(id,account,sku,created,expires,status,name,snapshot,txn,amount) VALUES ('test','demo','ccbox-7d',?,?,'paid','test','{}','mock_test',3900)", now.Unix(), now.Unix()); err != nil {
		t.Fatal(err)
	}
	s.CloseCommerce()
	if err = s.OpenCommerce(); !errors.Is(err, errCommerceMode) {
		s.CloseCommerce()
		t.Fatalf("legacy SQLite accepted: %v", err)
	}
	if _, err = s.IssueForDays(7); !errors.Is(err, errCommerceMode) {
		t.Fatalf("legacy ledger accepted: %v", err)
	}
}

func TestProductionColdBackupPreservesActivationAndOrders(t *testing.T) {
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	s := NewStore(src, key)
	now := time.Now().Truncate(time.Second)
	device := strings.Repeat("f", 64)
	token, account, err := s.Register("rc-backup-user", "password1", device, DeviceMeta{}, now)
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
	id := strings.Repeat("d", 24)
	// An old pending order is imported once. Cancelling it must survive restore.
	if err = s.withCatalog(func(dir string, _ *Catalog) error {
		return writeLedger(dir, filepath.Join(dir, account.ID+".json"), []Order{{ID: id, Product: defaultProducts()[0], Created: now.Unix(), Status: "pending"}})
	}); err != nil {
		t.Fatal(err)
	}
	if err = s.OpenCommerce(); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ShopOrders(account.ID, "cancel", id, 0, now); err != nil {
		t.Fatal(err)
	}
	s.CloseCommerce()
	dest := t.TempDir()
	if err = os.CopyFS(dest, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	restored := NewStore(dest, key)
	if err = restored.OpenCommerce(); err != nil {
		t.Fatal(err)
	}
	defer restored.CloseCommerce()
	var health string
	if err = restored.commerce.QueryRow("PRAGMA integrity_check").Scan(&health); err != nil || health != "ok" {
		t.Fatal(health, err)
	}
	rows, err := restored.ShopOrders(account.ID, "list", "", 0, now)
	if err != nil || len(rows) != 1 || rows[0].ID != id || rows[0].Status != "cancelled" {
		t.Fatal("restored history mismatch", err)
	}
	if _, err = restored.ShopOrders(account.ID, "create", "ccbox-7d", 1, now); !errors.Is(err, ErrPaymentUnavailable) {
		t.Fatal("checkout enabled", err)
	}
	if _, err = restored.RedeemToAccount(token, device, code, now); !errors.Is(err, ErrRedeemedHere) {
		t.Fatal("redeemed code replayed", err)
	}
	renewal, err := restored.IssueForDays(30)
	if err != nil {
		t.Fatal(err)
	}
	after, err := restored.RedeemToAccount(token, device, renewal, now)
	if err != nil || after.ID != account.ID || after.Expires != now.Unix()+37*86400 {
		t.Fatal("restored activation or renewal changed", err)
	}
	original, err := s.Account(token, device, now)
	if err != nil || original.Expires != now.Unix()+7*86400 {
		t.Fatal("original changed", err)
	}
}
