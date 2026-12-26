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

func TestDisplayStoreCannotCreateDeadOrders(t *testing.T) {
	_, store, _ := newTestAdmin(t)
	device := strings.Repeat("e", 64)
	token, u, err := store.Register("display-buyer", "password1", device, license.DeviceMeta{}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	api := newAccountAPI(store, time.Now)
	req := httptest.NewRequest("POST", "/v1/account/orders", nil)
	_, err = api.orders(req, accountRequest{Device: device, Username: u.Username, Action: "create", Target: "ccbox-7d", Revision: "1"}, token)
	if err == nil {
		t.Fatal("display mode accepted an unpayable order")
	}
}

func TestShopRoleBoundaries(t *testing.T) {
	for _, role := range []string{"owner", "support", "viewer", "operations", "publisher"} {
		if allowed(role, "POST", "orders/refund") != (role == "owner") ||
			allowed(role, "POST", "storefront") != (role == "owner" || role == "operations") {
			t.Fatal("unexpected store permissions", role)
		}
	}
}

func newSandboxAdmin(t *testing.T) (*adminClient, *license.Store, *adminServer) {
	store, _, err := license.NewPaymentSandbox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = store.OpenCommerce(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.CloseCommerce)
	server := newAdminServer(store, t.TempDir(), "operator", strings.Repeat("p", 32), nil)
	mux := http.NewServeMux()
	server.register(mux)
	return &adminClient{t: t, mux: mux}, store, server
}
func TestShopAdminAndPurchases(t *testing.T) {
	admin, store, _ := newSandboxAdmin(t)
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
	for _, channel := range []string{"wechat", "alipay"} {
		req.Channel = channel
		orders(501)
	}
	req.Channel = ""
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

func TestSandboxPaymentTrustBoundary(t *testing.T) {
	store, _, err := license.NewPaymentSandbox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = store.OpenCommerce(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.CloseCommerce)
	mux := http.NewServeMux()
	registerAccountAPI(mux, store)
	now := time.Now()
	device := strings.Repeat("b", 64)
	token, user, err := store.Register("checkout-buyer", "password1", device, license.DeviceMeta{}, now)
	if err != nil {
		t.Fatal(err)
	}
	orders, err := store.ShopOrders(user.ID, "create", "ccbox-7d", 1, now)
	if err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"username": user.Username, "device": device, "action": "pay", "target": orders[0].ID, "channel": "mock"}
	post := func(auth string, want int) {
		t.Helper()
		data, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "/v1/account/orders", bytes.NewReader(data))
		req.Header.Set("Authorization", "Bearer "+auth)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("status %d, want %d: %s", w.Code, want, w.Body)
		}
	}
	post("", 401)
	for _, key := range []string{"price_fen", "amount_fen", "success", "days", "paid_at", "payment"} {
		body[key] = 1
		post(token, 400)
		delete(body, key)
	}
	body["channel"] = "wechat"
	post(token, 501)
	body["channel"] = "alipay"
	post(token, 501)
	current, err := store.Account(token, device, now)
	if err != nil || current.Expires != user.Expires {
		t.Fatal("invalid request granted license", err)
	}
	body["channel"] = "mock"
	post(token, 200)
	post(token, 200)
	current, err = store.Account(token, device, time.Now())
	if err != nil || current.Expires < now.Add(7*24*time.Hour).Unix() || current.Expires > time.Now().Add(7*24*time.Hour).Unix() {
		t.Fatal("unexpected duration", current, err)
	}
}
