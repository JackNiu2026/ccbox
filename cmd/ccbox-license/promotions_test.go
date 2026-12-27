package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"github.com/sylvinus/agent-vm/internal/promotion"
	"image"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPromotionLifecycle(t *testing.T) {
	c, _, a := newTestAdmin(t)
	dir := t.TempDir()
	p := registerPromotions(c.mux, dir)
	a.promotions = p
	defer p.close()
	now := time.Unix(1800000000, 0)
	a.now = func() time.Time { return now }
	p.now = a.now
	for _, role := range []string{"support", "operations", "viewer", "publisher"} {
		if allowed(role, "POST", "promotions") || allowed(role, "GET", "promotions") {
			t.Fatal(role)
		}
	}
	const path = "api/promotions"
	if c.do("GET", path, "", nil).Code != 401 {
		t.Fatal("anonymous admin")
	}
	c.cookie = c.do("POST", "api/login", testOrigin, goodLogin).Result().Cookies()[0]
	if c.do("POST", path, "https://bad.example", promoChange{}).Code != 403 {
		t.Fatal("origin")
	}
	call := func(action, target string, status int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		body, _ := json.Marshal(map[string]string{"action": action, "target": target})
		c.mux.ServeHTTP(w, httptest.NewRequest("POST", promotion.Endpoint, bytes.NewReader(body)))
		if w.Code != status {
			t.Fatalf("%s: %d %s", action, w.Code, w.Body.String())
		}
		return w
	}
	list := func(prev string) []promotion.Card {
		t.Helper()
		w := call("list", prev, 200)
		if strings.Contains(w.Body.String(), "ref=") || strings.Contains(w.Body.String(), "private-name") {
			t.Fatal("private field exposed")
		}
		return decode[promotion.Feed](t, w).Cards
	}
	if len(list("")) != 0 {
		t.Fatal("default enabled")
	}
	if _, err := os.Stat(filepath.Join(dir, "promotions.sqlite")); !os.IsNotExist(err) {
		t.Fatal("anonymous disk write")
	}
	change := func(in promoChange, status int) {
		t.Helper()
		in.Version = p.config.Version
		if w := c.do("POST", path, testOrigin, in); w.Code != status {
			t.Fatalf("%s %d %s", in.Action, w.Code, w.Body.String())
		}
	}
	settings := promoChange{Action: "settings", Enabled: true, Domains: []string{"shop.example.com"}}
	change(settings, 200)
	if c.do("POST", path, testOrigin, settings).Code != 409 {
		t.Fatal("stale overwrite")
	}
	item := campaign{Name: "private-name", URL: "https://shop.example.com/p?ref=ccbox", Status: "active", Card: promotion.Card{Title: "first", Platform: "store", Domain: "shop.example.com", Button: "open"}}
	save := func(c campaign, code int) { t.Helper(); change(promoChange{Action: "save", Item: c}, code) }
	for _, mutate := range []func(*campaign){
		func(c *campaign) { c.URL = "https://other.example.com"; c.Domain = "other.example.com" },
		func(c *campaign) { c.URL = "https://shop.example.com@other.example.com" },
		func(c *campaign) { c.Logo = "data:image/svg+xml;base64,YQ==" },
		func(c *campaign) { c.Title = "bad\u202etext" },
		func(c *campaign) { c.Start = 200; c.End = 199 },
		func(c *campaign) { c.Priority = 1000 },
	} {
		bad := item
		mutate(&bad)
		save(bad, 400)
	}
	save(item, 200)
	item.Priority = 1
	item.Title = "second"
	save(item, 200)
	item.Priority = 2
	item.Title = "future"
	item.Start = now.Unix() + 10
	item.End = now.Unix() + 20
	save(item, 200)
	cards := list("")
	if len(cards) != 2 || cards[0].Title != "second" || cards[1].Title != "first" {
		t.Fatal("ordering")
	}
	key := cards[0].Ticket
	if list(key)[0].Ticket != key {
		t.Fatal("refresh reset ticket")
	}
	for range 2 {
		call("view", key, 200)
		call("open", key, 200)
	}
	report := func() promoStat {
		w := c.do("GET", path, "", nil)
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
		return decode[struct{ Stats map[string]promoStat }](t, w).Stats[cards[0].ID]
	}
	if got := report(); got != (promoStat{1, 1, 1, 1}) {
		t.Fatal(got)
	}
	now = now.Add(10 * time.Second)
	live := list("")
	if len(live) != 2 || live[0].Title != "future" {
		t.Fatal("timed publish")
	}
	call("open", cards[1].Ticket, 410)
	now = now.Add(10 * time.Second)
	call("open", live[0].Ticket, 410)
	edit := p.config.Items[1]
	edit.URL += "2"
	save(edit, 200)
	call("open", key, 410)
	fresh := list("")[0].Ticket
	p.close()
	if got := report(); got.Views != 1 || got.Clicks != 1 {
		t.Fatal("stats lost")
	}
	if len(list("")) != 2 {
		t.Fatal("config lost")
	}
	now = now.Add(24 * time.Hour)
	// Advancing across a whole day also expires the owner's admin session.
	c.cookie = c.do("POST", "api/login", testOrigin, goodLogin).Result().Cookies()[0]
	if got := report(); got.TodayClicks != 0 || got.Clicks != 1 {
		t.Fatal("day rollover")
	}
	call("open", fresh, 410)
	fresh = list("")[0].Ticket
	settings.Enabled = false
	change(settings, 200)
	call("open", fresh, 410)
	if len(list("")) != 0 {
		t.Fatal("switch ignored")
	}
	settings.Enabled = true
	settings.Domains = nil
	change(settings, 200)
	if len(list("")) != 0 || p.config.Items[1].Status != "paused" {
		t.Fatal("domain removal")
	}
	change(promoChange{Action: "delete", Item: edit}, 200)
	if len(p.config.Items) != 2 {
		t.Fatal("delete")
	}
	for _, file := range []string{"orders.sqlite", "ledger.json", "catalog.json"} {
		if _, err := os.Stat(filepath.Join(dir, file)); !os.IsNotExist(err) {
			t.Fatal(file)
		}
	}
}

func TestPromotionLogo(t *testing.T) {
	for _, size := range []int{96, 97} {
		var b bytes.Buffer
		if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, size, size))); err != nil {
			t.Fatal(err)
		}
		b.WriteString("discard-metadata")
		data, e := cleanPromoLogo("data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes()))
		if (e == nil) != (size == 96) {
			t.Fatal(size, e)
		}
		if e == nil {
			raw, _ := base64.StdEncoding.DecodeString(strings.Split(data, ",")[1])
			if bytes.Contains(raw, []byte("discard")) {
				t.Fatal("trailing bytes")
			}
		}
	}
}
