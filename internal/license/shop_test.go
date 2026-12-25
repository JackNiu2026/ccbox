package license

import (
	"strings"
	"sync"
	"testing"
	"time"
)

func TestShopConcurrentCheckouts(t *testing.T) {
	dir := t.TempDir()
	buyer := strings.Repeat("a", 32)
	plan := defaultProducts()[0]
	var workers sync.WaitGroup
	for range 8 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			store := NewStore(dir, nil)
			orders, err := store.ShopOrders(buyer, "create", plan.ID, plan.Revision, time.Now())
			if err != nil || len(orders) != 1 || orders[0].Product != plan {
				t.Errorf("checkout: %+v %v", orders, err)
			}
		}()
	}
	workers.Wait()
	orders, err := NewStore(dir, nil).ShopOrders(buyer, "list", "", 0, time.Now())
	if err != nil || len(orders) != 1 || orders[0].Status != "pending" {
		t.Fatalf("stored orders: %+v %v", orders, err)
	}
}
