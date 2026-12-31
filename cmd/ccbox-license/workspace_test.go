package main

import (
	"strings"
	"testing"
	"time"

	"github.com/sylvinus/agent-vm/internal/license"
)

func TestWorkspaceOrders(t *testing.T) {
	now := time.Now()
	rows := []license.AdminReceipt{
		{ID: "w1", Days: 7, Account: "client", Created: now.Unix(), Status: "paid", Payment: &license.Payment{ID: "txn-a", Channel: "wechat", Amount: 3900, Currency: "CNY", PaidAt: now.Unix()}},
		{ID: "w2", Days: 30, Account: "client", Status: "refunded", Payment: &license.Payment{ID: "txn-b", Channel: "wechat", Amount: 9900, Currency: "CNY", PaidAt: now.Unix() + 1, RefundedAt: now.Unix() + 3, RefundFen: 1900}},
		{ID: "m1", Account: "demo", Status: "paid", Payment: &license.Payment{ID: "m11", Channel: "mock", Amount: 9900, PaidAt: now.Unix()}},
		{ID: "p1", Status: "pending"},
	}
	external := []saleView{{sale: sale{ID: "M1", Fee: 9900}}, {sale: sale{ID: "m11", Fee: 9900}}, {sale: sale{ID: "TXN-A", Fee: 3900}}, {sale: sale{ID: "W2", Fee: 9900}}, {sale: sale{ID: "other", Fee: 100}}}
	all, real := consolidate(external, rows, nil)
	if len(all) != 5 || len(real) != 3 {
		t.Fatal(len(all), len(real))
	}
	var sum salesTotal
	for _, v := range real {
		sum.add(v.sale)
		sum.Refunds += v.Refund
	}
	if sum.Gross != 13900 || sum.Refunds != 1900 || sum.Renewals != 1 {
		t.Fatal(sum)
	}
	if !all[0].Duplicate {
		t.Fatal("duplicate flag missing")
	}
}
func TestWorkspaceWindow(t *testing.T) {
	c, _, _ := newTestAdmin(t)
	c.cookie = c.do("POST", "api/login", testOrigin, goodLogin).Result().Cookies()[0]
	for _, p := range []string{"business?from=2025-02-29&to=2025-03-03", "business?from=2021-01-01&to=2025-01-01", "business?from=2025-01-02&to=2025-01-01", "search?q=" + strings.Repeat("fe", 16), "codes?q=" + strings.Repeat("00", 16), "search?q=" + strings.Repeat("abcd-", 7) + "abcd"} {
		if got := c.do("GET", "api/"+p, "", nil); got.Code != 400 {
			t.Errorf("%s: %d", p, got.Code)
		}
	}
	for _, p := range []string{"business?from=2025-01-01&to=2025-01-03", "sales?scope=all", "sales?scope=refunds", "users?status=trial", "users?status=expiring"} {
		w := c.do("GET", "api/"+p, "", nil)
		if w.Code != 200 {
			t.Fatal(p, w.Code)
		}
		if strings.HasPrefix(p, "business") {
			d := decode[struct{ Days []dailyBusiness }](t, w)
			if len(d.Days) != 3 || d.Days[2].Date != "2025-01-03" {
				t.Fatal("window")
			}
		}
	}
}

func seedWorkspace(t *testing.T) (*adminClient, *adminServer, string, string) {
	c, store, a := newSandboxAdmin(t)
	owner := securityLogin(t, c, "operator", goodLogin["password"])
	now := time.Now()
	device := strings.Repeat("a", 64)
	if _, err := store.DeviceTrialGrant(device, true, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	_, buyer, err := store.Register("workspace-buyer", "password1", device, license.DeviceMeta{Platform: "windows"}, now)
	if err != nil {
		t.Fatal(err)
	}
	orders, err := store.ShopOrders(buyer.ID, "create", "ccbox-7d", 1, now)
	if err != nil || len(orders) != 1 {
		t.Fatal(err)
	}
	sales := map[string]any{"id": "QQ-Demo-001", "account": buyer.ID, "channel": "QQ", "days": 7, "fee": 3900, "paid": now.Unix(), "kind": "new"}
	if w := owner.do("POST", "api/sales", testOrigin, sales); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if w := owner.do("POST", "api/codes", testOrigin, map[string]any{"count": 3, "duration_days": 30, "note": "测试批次"}); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if w := owner.do("POST", "api/operators", testOrigin, map[string]string{"action": "create", "user": "helper", "password": "test-operator-temp", "role": "support"}); w.Code != 200 {
		t.Fatal(w.Body)
	}
	return owner, a, buyer.ID, orders[0].ID
}

func TestWorkspaceScopes(t *testing.T) {
	owner, a, id, order := seedWorkspace(t)
	support := securityLogin(t, owner, "helper", "test-operator-temp")
	for _, path := range []string{"sales?scope=all", "users/detail?id=" + id, "search?q=" + order} {
		for i, c := range []*adminClient{owner, support} {
			w := c.do("GET", "api/"+path, "", nil)
			if w.Code != 200 || strings.Contains(w.Body.String(), order) != (i == 0) {
				t.Fatalf("incorrect visibility %s role %d status %d", path, i, w.Code)
			}
		}
	}
	for _, path := range []string{"users?status=trial", "users?q=aaaaaaaaaaaaaaaaa", "sales?scope=all&source=external"} {
		w := owner.do("GET", "api/"+path, "", nil)
		if w.Code != 200 || decode[struct{ Total int }](t, w).Total != 1 {
			t.Fatal(path)
		}
	}
	if w := owner.do("GET", "api/search?q=AAAAAAAA-AAAAAAAA-AAAAAAAA-AAAAAAAA", "", nil); w.Code != 400 {
		t.Fatal(w.Code)
	}
	device := strings.Repeat("a", 64)
	now := time.Now()
	token, _, err := a.store.Login("workspace-buyer", "password1", device, license.DeviceMeta{}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.store.PayLicense(token, device, id, order, "mock", now); err != nil {
		t.Fatal(err)
	}
	for i, c := range []*adminClient{owner, support} {
		w := c.do("GET", "api/users/detail?id="+id, "", nil)
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
		user := decode[struct{ User license.UserInfo }](t, w).User
		if len(user.Events) == 0 || user.Events[0].Source != license.SourceShop {
			t.Fatal("missing shop event")
		}
		event := user.Events[0]
		if i == 0 && event.Ref != order || i == 1 && (event.Ref != "" || event.Note != "" || strings.Contains(w.Body.String(), order)) {
			t.Fatal("unexpected transaction access", i)
		}
	}
	if w := support.do("GET", "api/orders", "", nil); w.Code != 403 {
		t.Fatal(w.Code)
	}
}

func TestWorkspaceSearchPagination(t *testing.T) {
	owner, a, id, order := seedWorkspace(t)
	now := time.Now()
	for i := 0; i < 50; i++ {
		if _, err := a.store.ShopOrders(id, "cancel", order, 0, now); err != nil {
			t.Fatal(err)
		}
		orders, err := a.store.ShopOrders(id, "create", "ccbox-7d", 1, now.Add(time.Duration(i+1)*time.Second))
		if err != nil || len(orders) == 0 {
			t.Fatal(err)
		}
		order = orders[0].ID
		now = now.Add(time.Duration(i+1) * time.Second)
	}
	a.now = func() time.Time { return now.Add(24 * time.Hour) }
	owner = securityLogin(t, owner, "operator", goodLogin["password"])
	seen := map[string]bool{}
	for _, page := range []string{"1", "2"} {
		w := owner.do("GET", "api/search?q="+id[:20]+"&size=50&page="+page, "", nil)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body)
		}
		for _, hit := range decode[struct{ Items []struct{ Type, ID string } }](t, w).Items {
			if hit.Type == "client" {
				seen[hit.ID] = true
			}
		}
	}
	if len(seen) != 51 {
		t.Fatal(len(seen))
	}
	records, err := a.store.AdminReceipts(false)
	if err != nil || len(records) != 51 || records[0].Status != "pending" {
		t.Fatal("search changed order state", err)
	}
}

func TestWorkspaceMockReceipt(t *testing.T) {
	_, s, _ := newSandboxAdmin(t)
	device := strings.Repeat("c", 64)
	now := time.Now()
	token, u, err := s.Register("mock-buyer", "password1", device, license.DeviceMeta{}, now)
	if err != nil {
		t.Fatal(err)
	}
	orders, err := s.ShopOrders(u.ID, "create", "ccbox-7d", 1, now)
	if err != nil || len(orders) != 1 {
		t.Fatal(err)
	}
	if before, err := s.AdminReceipts(true); err != nil || len(before) != 0 {
		t.Fatal(err, before)
	}
	if err := s.PayLicense(token, device, u.ID, orders[0].ID, "mock", now); err != nil {
		t.Fatal(err)
	}
	receipts, err := s.AdminReceipts(true)
	if err != nil || len(receipts) != 1 || receipts[0].Days != 7 || receipts[0].Account != u.ID {
		t.Fatal(err, receipts)
	}
	all, real := consolidate(nil, receipts, nil)
	if activated, err := s.AdminFirstActivations(); err != nil || len(activated) != 0 {
		t.Fatal("mock payment counted as activation", err)
	}
	if len(real) != 0 || len(all) != 1 || !all[0].Mock {
		t.Fatal(all, real)
	}
}

func TestWorkspaceRenewalsIgnoreOtherProducts(t *testing.T) {
	var rows []license.AdminReceipt
	for i, days := range []int{0, 7, 0, 30} {
		id := string(rune('a' + i))
		rows = append(rows, license.AdminReceipt{ID: id, Account: "buyer", Days: days, Payment: &license.Payment{Channel: "wechat", ID: "txn-" + id, Amount: 100, Currency: "CNY", PaidAt: 100 + int64(i)}})
	}
	_, real := consolidate(nil, rows, nil)
	var sum salesTotal
	for _, r := range real {
		sum.add(r.sale)
	}
	if sum.Renewals != 1 || sum.Gross != 400 || real[0].Kind != "renew" {
		t.Fatalf("wrong revenue or renewal count: %+v", sum)
	}
}

// The workbench must never return the detailed report, even for the owner.
func TestWorkbenchSummary(t *testing.T) {
	owner, _, _, _ := seedWorkspace(t)
	support := securityLogin(t, owner, "helper", "test-operator-temp")
	for _, role := range []string{"operations", "viewer"} {
		if w := owner.do("POST", "api/operators", testOrigin, map[string]string{"action": "create", "user": role, "password": "test-operator-temp", "role": role}); w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
	for role, c := range map[string]*adminClient{
		"owner": owner, "support": support,
		"operations": securityLogin(t, owner, "operations", "test-operator-temp"),
		"viewer":     securityLogin(t, owner, "viewer", "test-operator-temp"),
	} {
		w := c.do("GET", "api/overview?view=workbench", "", nil)
		if role == "viewer" {
			if w.Code != 403 {
				t.Errorf("viewer overview status %d", w.Code)
			}
		} else {
			if w.Code != 200 {
				t.Fatal(role, w.Code)
			}
			data := decode[map[string]any](t, w)
			if data["total"] != float64(1) || data["today"] != float64(1) || data["pending"] == nil {
				t.Errorf("missing workbench counters for %s", role)
			}
			if role == "support" {
				if _, ok := data["revenue"]; ok {
					t.Error("financial details exposed to support")
				}
			} else {
				totals, ok := data["revenue"].(map[string]any)
				if !ok || totals["month_gross"] != float64(3900) || totals["today_orders"] != float64(1) {
					t.Error("wrong sales totals", role)
				}
			}
			for _, field := range []string{"channels", "month", "days", "sales", "series", "converted", "buyers", "batches", "renewed", "gross"} {
				if _, found := data[field]; found {
					t.Errorf("unexpected %s in workbench", field)
				}
			}
			if (data["inventory"] != nil) != (role != "support") || (data["unmatched"] != nil) != (role != "support") || (data["audit_ok"] != nil) != (role == "owner") {
				t.Errorf("wrong task scope %s", role)
			}
		}
		report := c.do("GET", "api/business", "", nil)
		if role == "support" {
			if report.Code != 403 {
				t.Errorf("support analytics status %d", report.Code)
			}
		} else {
			if report.Code != 200 {
				t.Fatal(report.Code)
			}
			data := decode[struct {
				Today     dailyBusiness
				Month     salesTotal
				Inventory map[int]int
			}](t, report)
			if data.Today.Gross != 3900 || data.Month.Gross != 3900 || data.Inventory[30] != 3 {
				t.Errorf("wrong analytics %s: %+v", role, data)
			}
		}
	}
}

func TestWorkbenchAnalyticsCustomWindow(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 1, 0, 0, businessZone)
	previous := now.Add(-2 * time.Minute)
	history := reportWindow{start: now.AddDate(0, 0, -10), days: 1}
	sales := []saleView{{sale: sale{Paid: previous.Unix(), Fee: 3900}}, {sale: sale{Paid: now.Unix(), Fee: 9900}}}
	data := businessStats(now, businessBook{}, license.Snapshot{}, []license.UserInfo{{Created: previous.Unix()}}, license.AdminActivity{}, sales, history)
	days := data["days"].([]dailyBusiness)
	today, ok := data["today"].(*dailyBusiness)
	yesterday, prevOK := data["yesterday"].(*dailyBusiness)
	if len(days) != 1 || days[0].Gross != 0 || !ok || !prevOK || today.Gross != 9900 || yesterday.Gross != 3900 || yesterday.Registered != 1 {
		t.Error("date filter changed current metrics")
	}
}

func TestWorkbenchDailyActivations(t *testing.T) {
	c, s, _ := newSandboxAdmin(t)
	owner := securityLogin(t, c, "operator", goodLogin["password"])
	now := time.Now()
	device := strings.Repeat("b", 64)
	token, _, err := s.Register("active-test", "password1", device, license.DeviceMeta{}, now)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		code, err := s.IssueForDays(7)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.RedeemToAccount(token, device, code, now); err != nil {
			t.Fatal(err)
		}
	}
	w := owner.do("GET", "api/overview?view=workbench", "", nil)
	data := decode[struct {
		Trend []struct {
			Date      string
			Activated int
		}
	}](t, w)
	if len(data.Trend) != 30 || data.Trend[29].Activated != 1 || data.Trend[29].Date != dayOf(now.Unix()) {
		t.Fatalf("expected a single new account: %+v", data)
	}
}

func TestWorkbenchSalesBoundary(t *testing.T) {
	now := time.Date(2026, 12, 31, 0, 30, 0, 0, businessZone).UTC()
	recent := []saleView{
		{sale: sale{Paid: now.Unix(), Fee: 3900, Refund: 100}},
		{sale: sale{Paid: now.Add(-time.Hour).Unix(), Fee: 9900}},
		{sale: sale{Paid: now.AddDate(0, 0, -30).Unix(), Fee: 3900}},
		{sale: sale{Paid: now.AddDate(0, 0, -31).Unix(), Fee: 9900}},
	}
	summary := workbenchRevenue(now, recent)
	if summary.MonthGross != 17700 || summary.MonthOrders != 3 || summary.TodayOrders != 1 || summary.Daily[29] != 3900 || summary.Daily[28] != 9900 || summary.Daily[0] != 0 {
		t.Fatal(summary)
	}
}

func TestWorkbenchLoginFailures(t *testing.T) {
	owner, a, _, _ := seedWorkspace(t)
	now := time.Now()
	a.now = func() time.Time { return now }
	for _, age := range []time.Duration{-time.Minute, time.Hour, 24 * time.Hour, 24*time.Hour + time.Second} {
		a.audit.record(now.Add(-age), "login.failed", "", "")
	}
	a.audit.record(now, "login.success", "", "")
	w := owner.do("GET", "api/overview?view=workbench", "", nil)
	if count := decode[map[string]any](t, w)["login_failures"]; count != float64(2) {
		t.Errorf("wrong login alert count: %v", count)
	}
	log := owner.do("GET", "api/audit?action=recent-failures", "", nil)
	rows := decode[struct {
		Total int
		Items []auditEntry
	}](t, log)
	if rows.Total != 2 || len(rows.Items) != 2 {
		t.Fatalf("login alert leads to %d entries", rows.Total)
	}
	for _, entry := range rows.Items {
		if entry.Action != "login.failed" || entry.Time > now.Unix() || entry.Time < now.Add(-24*time.Hour).Unix() {
			t.Error("unexpected login entry")
		}
	}
}

func TestDualChannelRevenue(t *testing.T) {
	now := time.Date(2026, 5, 12, 12, 0, 0, 0, businessZone)
	yesterday := now.Add(-24 * time.Hour).Unix()
	receipts := []license.AdminReceipt{
		{ID: "w", Account: "buyer", Days: 7, Payment: &license.Payment{ID: "wx1", Channel: "wechat", Currency: "CNY", Amount: 3900, PaidAt: yesterday}},
		{ID: "a", Account: "buyer", Days: 30, Payment: &license.Payment{ID: "ali2", Channel: "alipay", Currency: "CNY", Amount: 9900, PaidAt: yesterday + 1, RefundedAt: now.Unix(), RefundFen: 900}},
		{ID: "bad", Payment: &license.Payment{ID: "ali3", Channel: "alipay", Currency: "USD", Amount: 900, PaidAt: yesterday}},
	}
	all, real := consolidate([]saleView{{sale: sale{ID: "ALI2", Fee: 9900}}, {sale: sale{ID: "A", Fee: 9900}}}, receipts, nil)
	if len(all) != 3 || len(real) != 2 || !real[0].Duplicate || real[0].Channel != "支付宝" || real[1].Channel != "微信支付" {
		t.Fatalf("rows: %+v / %+v", all, real)
	}
	stats := businessStats(now, businessBook{}, license.Snapshot{}, nil, license.AdminActivity{}, real)
	days := stats["days"].([]dailyBusiness)
	ali := stats["channels"].(map[string]*salesTotal)["支付宝"]
	if days[28].Gross != 13800 || days[28].Refunds != 0 || days[29].Refunds != 900 || ali == nil || ali.Gross != 9900 || ali.Refunds != 900 || ali.Renewals != 1 || workbenchRevenue(now, real).MonthGross != 13800 {
		t.Fatalf("unexpected totals %+v", stats)
	}
}
