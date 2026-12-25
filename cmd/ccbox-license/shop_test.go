package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sylvinus/agent-vm/internal/license"
)

func TestShopAdminAndPurchases(t *testing.T) {
	admin, store, _ := newTestAdmin(t)
	mux := http.NewServeMux()
	registerAccountAPI(mux, store)
	device := strings.Repeat("a", 64)
	token, buyer, err := store.Register("store-buyer", "password1", device, license.DeviceMeta{}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	type response struct {
		Products []license.Product
		Orders   []license.Order
	}
	call := func(path, auth string, req accountRequest, status int) response {
		t.Helper()
		data, _ := json.Marshal(req)
		r := httptest.NewRequest("POST", "/v1/account/"+path, bytes.NewReader(data))
		if auth != "" {
			r.Header.Set("Authorization", "Bearer "+auth)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s got %d, want %d: %s", path, req.Action, w.Code, status, w.Body)
		}
		return decode[response](t, w)
	}
	catalog := func() []license.Product { return call("catalog", "", accountRequest{}, 200).Products }
	p := catalog()
	if len(p) != 2 || p[0].Days != 7 || p[0].Price != 3900 || p[1].Days != 30 || p[1].Price != 9900 {
		t.Fatalf("default catalog: %+v", p)
	}
	update := func(price int, enabled bool, revision, status int) {
		t.Helper()
		w := admin.do("POST", "api/products", testOrigin, map[string]any{"id": p[0].ID, "price_fen": price, "enabled": enabled, "revision": revision})
		if w.Code != status {
			t.Fatalf("update: %d %s", w.Code, w.Body)
		}
	}
	update(1, false, 1, 401)
	admin.cookie = admin.do("POST", "api/login", testOrigin, goodLogin).Result().Cookies()[0]
	update(0, true, 1, 400)
	update(100000000, true, 1, 400)
	req := accountRequest{Device: device, Username: buyer.Username, Action: "create", Target: p[0].ID, Revision: "1"}
	call("orders", "", req, 401)
	orders := func(status int) []license.Order { return call("orders", token, req, status).Orders }
	first := orders(200)[0]
	if again := orders(200); len(again) != 1 || again[0] != first || first.Product != p[0] || first.Status != "pending" {
		t.Fatalf("duplicate: %+v", again)
	}
	update(4123, true, 1, 200)
	update(1, true, 1, 409)
	orders(409)
	if got := catalog(); got[0].Price != 4123 || got[0].Revision != 2 || got[1] != p[1] {
		t.Fatal(got)
	}
	req.Action = "list"
	if orders(200)[0] != first {
		t.Fatal("admin price change rewrote order")
	}
	req.Target, req.Action = first.ID, "pay"
	orders(501)
	req.Action = "cancel"
	other, info, err := store.Register("another-buyer", "password1", device, license.DeviceMeta{}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	call("orders", other, req, 409)
	req.Username = info.Username
	call("orders", other, req, 404)
	req.Username = buyer.Username
	if orders(200)[0].Status != "cancelled" {
		t.Fatal("not cancelled")
	}
	req.Action, req.Target, req.Revision = "create", p[0].ID, "2"
	if orders(200)[0].Product.Price != 4123 {
		t.Fatal("stale price")
	}
	update(4123, false, 2, 200)
	hidden := decode[response](t, admin.do("GET", "api/products", "", nil)).Products
	if len(hidden) != 2 || hidden[0].Enabled || hidden[0].Price != 4123 || hidden[1] != p[1] {
		t.Fatalf("admin lost delisted product: %+v", hidden)
	}
	if got := catalog(); len(got) != 1 || got[0] != p[1] {
		t.Fatal(got)
	}
	req.Revision = "3"
	orders(409)
	req.Target, req.Revision = p[1].ID, "1"
	if orders(200)[0].Product != p[1] {
		t.Fatal("wrong monthly order")
	}
	current, err := store.Account(token, device, time.Now())
	if err != nil || current.Expires != buyer.Expires {
		t.Fatal("unexpected entitlement", current, err)
	}
}
