package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sylvinus/agent-vm/internal/host"
	"github.com/sylvinus/agent-vm/internal/license"
)

func TestExternalOrderLifecycle(t *testing.T) {
	c, store, s := newTestAdmin(t)
	c.cookie = c.do("POST", "api/login", testOrigin, goodLogin).Result().Cookies()[0]
	now := time.Now().Truncate(time.Second)
	s.now = func() time.Time { return now }
	device := strings.Repeat("b", 64)
	if _, err := store.DeviceTrialGrant(device, true, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	token, u, err := store.Register("buyer01", "password1", device, license.DeviceMeta{Platform: "windows"}, now)
	if err != nil {
		t.Fatal(err)
	}
	issued := decode[struct {
		Codes []string
		Batch string
	}](t, c.do("POST", "api/codes", testOrigin, map[string]any{"duration_days": 7, "count": 1}))
	id := license.CodeID(issued.Codes[0])
	post := func(path string, data any, want int) {
		t.Helper()
		if o, ok := data.(sale); ok {
			data = map[string]any{"id": o.ID, "channel": o.Channel, "account": o.Account, "code": o.Code, "kind": o.Kind, "days": o.Days, "fee": o.Fee, "paid": o.Paid, "refund": o.Refund}
		}
		if got := c.do("POST", "api/"+path, testOrigin, data); got.Code != want {
			t.Fatalf("%s status %d, want %d: %s", path, got.Code, want, got.Body)
		}
	}
	o := sale{ID: "QQ-0001", Code: id, Channel: "QQ", Days: 7, Fee: 3900, Kind: "new", Paid: now.Unix()}
	invalid := o
	invalid.Fee = -1
	post("sales", invalid, 400)
	invalid = o
	invalid.Days = 30
	post("sales", invalid, 400)
	invalid = o
	invalid.Channel = "unknown"
	post("sales", invalid, 400)
	invalid = o
	invalid.Code = issued.Codes[0]
	post("sales", invalid, 400)
	post("sales", o, 200)
	invalid = o
	invalid.ID = "QQ-0002"
	post("sales", invalid, 400)
	invalid = o
	invalid.ID = "qq-0001"
	invalid.Code = ""
	invalid.Account = u.ID
	post("sales", invalid, 400)
	type stats struct {
		Inventory                                     map[string]int
		Buyers, Converted, Linked, Followed, Expiring int
		Month                                         salesTotal
		Versions                                      map[string]int
	}
	summary := func() stats { return decode[stats](t, c.do("GET", "api/business", "", nil)) }
	if d := summary(); d.Month.Gross != 3900 || d.Inventory["7"] != 0 || d.Buyers != 0 {
		t.Fatalf("unlinked: %+v", d)
	}
	if _, err = store.RedeemToAccount(token, device, issued.Codes[0], now); err != nil {
		t.Fatal(err)
	}
	before, err := store.User(u.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	rows := decode[struct{ Items []saleView }](t, c.do("GET", "api/sales?q=buyer01", "", nil))
	if len(rows.Items) != 1 || rows.Items[0].Batch != issued.Batch || rows.Items[0].Account != u.ID || rows.Items[0].Mismatch {
		t.Fatalf("missing link %+v", rows)
	}
	post("versions", map[string]any{"account": u.ID, "version": "1.3.1"}, 200)
	post("reminders", map[string]any{"account": u.ID, "expires": before.Expires - 1}, 400)
	post("reminders", map[string]any{"account": u.ID, "expires": before.Expires}, 200)
	if d := summary(); d.Converted != 1 || d.Linked != 1 || d.Followed != 1 || d.Expiring != 1 || d.Versions["1.3.1"] != 1 {
		t.Fatalf("conversion %+v", d)
	}
	if pending := decode[struct{ Total int }](t, c.do("GET", "api/reminders?pending=1", "", nil)); pending.Total != 0 {
		t.Fatal("already followed")
	}
	detail := decode[struct {
		Customer struct {
			Trial   int64
			Version string
			Totals  salesTotal
		}
	}](t, c.do("GET", "api/users/detail?id="+u.ID, "", nil))
	if detail.Customer.Trial == 0 || detail.Customer.Totals.Gross != 3900 || detail.Customer.Version != "1.3.1" {
		t.Fatalf("bad customer summary: %+v", detail)
	}
	refund := sale{ID: o.ID, Kind: "refund", Refund: 4000}
	post("sales", refund, 400)
	refund.Refund = 3900
	post("sales", refund, 200)
	post("sales", refund, 400)
	if d := summary(); d.Month.Refunds != 3900 || d.Buyers != 0 || d.Converted != 0 {
		t.Fatalf("refund: %+v", d)
	}
	after, err := store.User(u.ID, now)
	if err != nil || before.Expires != after.Expires {
		t.Fatal("account changed")
	}
	data, err := os.ReadFile(s.bookPath())
	if err != nil || strings.Contains(string(data), issued.Codes[0]) {
		t.Fatal("sales storage")
	}
	if w := c.do("GET", "api/audit?actor=operator&action=business.refund&q=QQ-0001", "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "QQ-0001") {
		t.Fatalf("missing audit: %s", w.Body)
	}
}

func TestBusinessRoles(t *testing.T) {
	c, _, s := newTestAdmin(t)
	dir := t.TempDir()
	if err := host.EnsurePrivateDir(dir); err != nil {
		t.Fatal(err)
	}
	file := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if err := host.ProtectFile(p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	pass := strings.Repeat("s", 24)
	secret := file("password", pass)
	var users []map[string]string
	for _, r := range []string{"operations", "viewer", "support", "publisher"} {
		users = append(users, map[string]string{"user": r, "role": r, "password_file": secret})
	}
	data, _ := json.Marshal(users)
	if err := s.loadOperators(file("operators.json", string(data))); err != nil {
		t.Fatal(err)
	}
	if err := s.loadOperators(file("bad.json", string(data)+" []")); err == nil {
		t.Fatal("trailing data")
	}
	for _, tc := range []struct{ role, yes, no string }{{"viewer", "business", "sales"}, {"support", "reminders", "business"}, {"operations", "sales", "audit"}, {"publisher", "session", "users"}} {
		c.cookie = nil
		login := c.do("POST", "api/login", testOrigin, map[string]string{"username": tc.role, "password": pass})
		if login.Code != 200 {
			t.Fatalf("%s: %s", tc.role, login.Body)
		}
		c.cookie = login.Result().Cookies()[0]
		if c.do("GET", "api/"+tc.yes, "", nil).Code != 200 || c.do("GET", "api/"+tc.no, "", nil).Code != 403 {
			t.Fatalf("role: %s", tc.role)
		}
		for _, path := range []string{"sales", "users/adjust", "codes/revoke"} {
			if w := c.do("POST", "api/"+path, testOrigin, map[string]any{"kind": "refund", "id": "QQ-001", "refund": 100}); w.Code != 403 {
				t.Fatalf("%s %s = %d", tc.role, path, w.Code)
			}
		}
		if tc.role == "operations" {
			if w := c.do("POST", "api/channels", testOrigin, map[string]any{"threshold": 0}); w.Code != 200 {
				t.Fatal(w.Body)
			}
		}
	}
	if w := c.do("GET", "api/business", "", nil); w.Code != 403 {
		t.Fatal("publisher financial access")
	}
	c.cookie = nil
	c.cookie = c.do("POST", "api/login", testOrigin, goodLogin).Result().Cookies()[0]
	if got := decode[struct{ Total int }](t, c.do("GET", "api/audit?actor=operations&action=business.channels", "", nil)); got.Total != 1 {
		t.Fatal("wrong operator")
	}
}

func TestBusinessMonthBoundary(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 1, 0, 0, businessZone)
	previous := now.Add(-2 * time.Minute)
	sales := []saleView{{sale: sale{ID: "one", Kind: "renew", Paid: previous.Unix(), Fee: 9900, Returned: now.Unix(), Refund: 1000}}}
	result := businessStats(now, businessBook{}, license.Snapshot{}, nil, license.AdminActivity{}, sales)
	month := result["month"].(salesTotal)
	days := result["days"].([]dailyBusiness)
	if month.Gross != 0 || month.Refunds != 1000 || days[28].Renewals != 1 || days[29].Refunds != 1000 {
		t.Fatal("incorrect reporting period")
	}
}
