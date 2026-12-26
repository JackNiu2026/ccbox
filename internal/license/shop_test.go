package license

import (
	"strings"
	"sync"
	"testing"
	"time"
)

func TestShopConcurrentCheckouts(t *testing.T) {
	owner, _, err := NewPaymentSandbox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = owner.OpenCommerce(); err != nil {
		t.Fatal(err)
	}
	defer owner.CloseCommerce()
	buyer := strings.Repeat("a", 32)
	plan := defaultProducts()[0]
	var workers sync.WaitGroup
	for range 8 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			store := &Store{dir: owner.dir, sandbox: true}
			if err := store.OpenCommerce(); err != nil {
				t.Error(err)
				return
			}
			defer store.CloseCommerce()
			orders, err := store.ShopOrders(buyer, "create", plan.ID, plan.Revision, time.Now())
			if err != nil || len(orders) != 1 || orders[0].Product != plan {
				t.Errorf("checkout: %+v %v", orders, err)
			}
		}()
	}
	workers.Wait()
	orders, err := owner.ShopOrders(buyer, "list", "", 0, time.Now())
	if err != nil || len(orders) != 1 || orders[0].Status != "pending" {
		t.Fatalf("stored orders: %+v %v", orders, err)
	}
}
