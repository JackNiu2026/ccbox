package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sylvinus/agent-vm/internal/license"
	"github.com/sylvinus/agent-vm/internal/supply"
)

type fixtureSupplier struct {
	supplierAPI
	stock, cost int
	widget      json.RawMessage
}

func (f *fixtureSupplier) Detail(_ context.Context, code string) (supply.Detail, error) {
	return supply.Detail{Item: supply.Item{Code: code}, Widget: f.widget}, nil
}
func (f *fixtureSupplier) Quote(_ context.Context, s supply.Spec) (supply.Quote, error) {
	return supply.Quote{Stock: f.stock, Cost: f.cost}, nil
}

func TestCatalogAndSupplyBoundaries(t *testing.T) {
	admin, store, web := newSandboxAdmin(t)
	now := time.Now()
	web.now = func() time.Time { return now }
	app := newAccountAPI(store, web.now)
	provider := &fixtureSupplier{stock: 2, cost: 1050}
	app.supplier = provider
	web.supplier = provider
	if w := admin.do("GET", "api/orders", "", nil); w.Code != 401 {
		t.Fatal(w.Code)
	}
	admin.cookie = admin.do("POST", "api/login", testOrigin, goodLogin).Result().Cookies()[0]
	post := func(path string, v any, want int) *httptest.ResponseRecorder {
		t.Helper()
		w := admin.do("POST", "api/"+path, testOrigin, v)
		if w.Code != want {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		return w
	}
	post("supplier", map[string]string{"action": "trade"}, 400)
	k := decode[license.Category](t, post("categories", license.Category{Name: "数字服务", Enabled: true}, 200))
	oldCategory := k
	self := decode[license.Product](t, post("products", license.Product{Name: "配置指导", Category: k.ID, Kind: "own", Enabled: true, Price: 6000}, 200))
	if self.Revision != 1 || self.ID == "" || !self.Enabled {
		t.Fatal(self)
	}
	post("products", license.Product{Name: "虚构授权", Days: 999, Kind: "license", Price: 1, Category: k.ID}, 400)
	listing := map[string]any{"name": "工具", "category": k.ID, "kind": "partner", "price_fen": 1700, "enabled": true,
		"binding": license.Binding{Spec: supply.Spec{Code: "PRIVATE-CODE"}, Ceiling: 1100}}
	provider.widget = json.RawMessage(`[{"name":"contact"}]`)
	post("products", listing, 400)
	provider.widget = nil
	item := decode[license.Product](t, post("products", listing, 200))
	req := httptest.NewRequest("POST", "/v1/account/catalog", nil)
	check := func(present bool) {
		t.Helper()
		result, err := app.catalog(req, accountRequest{}, "")
		if err != nil {
			t.Fatal(err)
		}
		encoded, _ := json.Marshal(result)
		body := string(encoded)
		if strings.Contains(body, item.ID) != present || strings.Contains(body, "PRIVATE-CODE") || strings.Contains(body, "ceiling_fen") {
			t.Fatal(body)
		}
	}
	check(true)
	app.supplier = nil
	check(false)
	app.supplier = provider
	accountDevice := strings.Repeat("b", 64)
	token, info, err := store.Register("buyer-one", "password1", accountDevice, license.DeviceMeta{}, now)
	if err != nil {
		t.Fatal(err)
	}
	in := accountRequest{Action: "create", Username: info.Username, Device: accountDevice, Target: item.ID, Revision: "1"}
	create := func(status int) {
		t.Helper()
		_, err := app.orders(req, in, token)
		w := httptest.NewRecorder()
		if err != nil {
			writePublicError(w, err)
		}
		if status != w.Code {
			t.Fatalf("got %d wanted %d: %v", w.Code, status, err)
		}
	}
	provider.stock = 0
	create(422)
	provider.stock = 1
	provider.cost = 1101
	create(422)
	provider.cost = 1099
	create(200)
	create(200)
	k.Enabled = false
	post("categories", k, 200)
	post("categories", oldCategory, 409)
	check(false)
	create(409)
	result := decode[struct {
		Orders []license.AdminOrder
		Total  int
	}](t, admin.do("GET", "api/orders?status=pending", "", nil))
	if result.Total != 1 || result.Orders[0].Product != item {
		t.Fatal(result)
	}
	now = now.Add(license.OrderLifetime)
	orders, err := store.ShopOrders(info.ID, "list", "", 0, now)
	if err != nil || orders[0].Status != "expired" {
		t.Fatal(orders, err)
	}
	if _, err = store.ShopOrders(info.ID, "cancel", orders[0].ID, 0, now); !errors.Is(err, license.ErrShopRequest) {
		t.Fatal(err)
	}
}
