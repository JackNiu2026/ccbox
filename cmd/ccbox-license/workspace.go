package main

import (
	"cmp"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sylvinus/agent-vm/internal/license"
)

var formattedCode = regexp.MustCompile(`(?i)^[a-f0-9]{32}$`)

type reportWindow struct {
	start time.Time
	days  int
}

func windowFor(r *http.Request, now time.Time) (reportWindow, error) {
	q := r.URL.Query()
	today, _ := time.ParseInLocation(time.DateOnly, dayOf(now.Unix()), businessZone)
	if q.Get("from") == "" && q.Get("to") == "" {
		return reportWindow{today.AddDate(0, 0, -29), 30}, nil
	}
	from, e1 := time.ParseInLocation(time.DateOnly, q.Get("from"), businessZone)
	to, e2 := time.ParseInLocation(time.DateOnly, q.Get("to"), businessZone)
	days := int(to.Sub(from)/(24*time.Hour)) + 1
	if e1 != nil || e2 != nil || days < 1 || days > 366 || to.After(today) {
		return reportWindow{}, badRequest("请选择截至今天、最多 366 天的日期范围")
	}
	return reportWindow{from, days}, nil
}

// One display row per order. A confirmed native receipt wins over a manually
// registered order sharing its order/transaction number. Keep the original
// external rows available in their own register for reconciliation.
func consolidate(external []saleView, native []license.AdminReceipt, users []license.UserInfo) ([]saleView, []saleView) {
	names := map[string]string{}
	for _, u := range users {
		names[u.ID] = u.Username
	}
	all := make([]saleView, 0, len(native)+len(external))
	var real []saleView
	byID := map[string]int{}
	confirmed := map[string]bool{}
	for _, o := range native {
		v := saleView{sale: sale{ID: o.ID, Channel: "客户端", Account: o.Account, Days: o.Days}, Source: "client", Created: o.Created, State: o.Status, Username: names[o.Account], Product: o.Name, Price: o.Price}
		if p := o.Payment; p != nil {
			v.Transaction = p.ID
			v.Mock = p.Channel == "mock"
			channel, nativePayment := map[string]string{"wechat": "微信支付", "alipay": "支付宝"}[p.Channel]
			if v.Mock {
				v.Channel = "模拟支付"
			} else if nativePayment {
				v.Channel = channel
			}
			v.Paid = p.PaidAt
			v.Fee = int64(p.Amount)
			if p.RefundedAt > 0 {
				v.Refund = int64(p.RefundFen)
				v.Returned = p.RefundedAt
			}
			if nativePayment && p.Currency == "CNY" && p.ID != "" && p.Amount > 0 && p.PaidAt > 0 {
				confirmed[o.ID] = true
			}
			if v.Mock || confirmed[o.ID] {
				byID[strings.ToLower(o.ID)] = len(all)
				if p.ID != "" {
					byID[strings.ToLower(p.ID)] = len(all)
				}
			}
		}
		all = append(all, v)
	}
	for _, v := range external {
		if i, ok := byID[strings.ToLower(v.ID)]; ok {
			all[i].Duplicate = true
			continue
		}
		v.Source = "external"
		v.Created = v.Paid
		v.State = "paid"
		if v.Refund > 0 {
			v.State = "refunded"
		}
		all = append(all, v)
	}
	slices.SortStableFunc(all, func(a, b saleView) int { return cmp.Compare(b.Created, a.Created) })
	for _, v := range all {
		if v.Source == "client" && !confirmed[v.ID] {
			continue
		}
		real = append(real, v)
	}
	slices.SortStableFunc(real, func(a, b saleView) int { return cmp.Compare(a.Paid, b.Paid) })
	buyers := map[string]bool{}
	for i := range real {
		v := &real[i]
		if v.Source == "client" && v.Days <= 0 {
			continue
		}
		if v.Source == "client" {
			v.Kind = "new"
			if buyers[v.Account] {
				v.Kind = "renew"
			}
		}
		if v.Account != "" && !v.Mismatch && v.Refund < v.Fee {
			buyers[v.Account] = true
		}
	}
	slices.Reverse(real)
	return all, real
}
func (a *adminServer) unified(r *http.Request, book businessBook, sales []saleView, users []license.UserInfo) (any, error) {
	var records []license.AdminReceipt
	var err error
	if allowed(actorRole(r), "GET", "orders") {
		records, err = a.store.AdminReceipts(false)
		if err != nil {
			return nil, err
		}
	}
	rows, _ := consolidate(sales, records, users)
	q := r.URL.Query()
	rows = slices.DeleteFunc(rows, func(v saleView) bool {
		if q.Get("scope") == "refunds" && v.Refund == 0 && v.State != "review" && v.State != "refunding" {
			return true
		}
		if id := q.Get("account"); id != "" && v.Account != id {
			return true
		}
		if source := q.Get("source"); source != "" && source != v.Source {
			return true
		}
		if status := q.Get("status"); status != "" && status != v.State {
			return true
		}
		return !contains(strings.Join([]string{v.ID, v.Channel, v.Username, v.Account, v.Product, v.Transaction, v.Code, v.Batch}, " "), strings.TrimSpace(q.Get("q")))
	})
	page, size := pageParams(r)
	data := paginate(rows, page, size)
	data["channels"] = book.Channels
	return data, nil
}

// Derive stock from the original register. Even a duplicate or refunded
// external order reserves its code and must not put it back into stock.
func availableInventory(book businessBook, snap license.Snapshot) map[int]int {
	assigned := make(map[string]bool)
	for _, order := range book.Sales {
		if order.Code != "" {
			assigned[order.Code] = true
		}
	}
	inventory := map[int]int{7: 0, 30: 0}
	for _, c := range snap.Codes {
		if c.Kind == license.KindCode && c.Status == license.StatusUnused && !assigned[c.ID] {
			inventory[c.DurationDays]++
		}
	}
	return inventory
}

func recentLoginFailure(e auditEntry, now time.Time) bool {
	return e.Action == "login.failed" && e.Time >= now.Add(-24*time.Hour).Unix() && e.Time <= now.Unix()
}

func (a *adminServer) addLoginAlerts(data map[string]any, now time.Time) {
	entries, err := a.audit.read(5000)
	failures := 0
	for _, e := range entries {
		if recentLoginFailure(e, now) {
			failures++
		}
	}
	data["login_failures"] = failures
	data["audit_ok"] = err == nil
}

const workbenchDays = 30

type activationDay struct {
	Date      string `json:"date"`
	Activated int    `json:"activated"`
}

func workbenchActivations(now time.Time, stamps []int64) [workbenchDays]activationDay {
	var days [workbenchDays]activationDay
	today := now.In(businessZone)
	counts := make(map[string]int)
	for _, at := range stamps {
		if at <= now.Unix() {
			counts[dayOf(at)]++
		}
	}
	for i := range days {
		date := today.AddDate(0, 0, i+1-workbenchDays).Format(time.DateOnly)
		days[i] = activationDay{date, counts[date]}
	}
	return days
}

type revenueSummary struct {
	Daily       [workbenchDays]int64 `json:"daily"`
	TodayOrders int                  `json:"today_orders"`
	MonthGross  int64                `json:"month_gross"`
	MonthOrders int                  `json:"month_orders"`
}

// This is gross sales in fen, using the same reconciled receipts as analytics.
// A calendar month can have 31 days, independent of the 30-day plot.
func workbenchRevenue(now time.Time, confirmed []saleView) revenueSummary {
	var result revenueSummary
	today := now.In(businessZone)
	month := today.Format("2006-01")
	index := make(map[string]int, workbenchDays)
	for i := range result.Daily {
		index[today.AddDate(0, 0, i+1-workbenchDays).Format(time.DateOnly)] = i
	}
	for _, o := range confirmed {
		if o.Paid <= 0 || o.Paid > now.Unix() {
			continue
		}
		day := dayOf(o.Paid)
		if strings.HasPrefix(day, month) {
			result.MonthGross += o.Fee
			result.MonthOrders++
		}
		if i, ok := index[day]; ok {
			result.Daily[i] += o.Fee
			if i == workbenchDays-1 {
				result.TodayOrders++
			}
		}
	}
	return result
}

// Only return aggregate counters and trends. The workbench never exposes
// individual receipts, linked accounts or per-channel financials.
func (a *adminServer) workbench(role string, now time.Time) (any, error) {
	users, err := a.store.Users(now)
	if err != nil {
		return nil, err
	}
	totals := userTotals(users, now)
	today := dayOf(now.Unix())
	registered := 0
	for _, u := range users {
		if dayOf(u.Created) == today {
			registered++
		}
	}
	data := map[string]any{"total": len(users), "active": totals[license.UserActive], "today": registered, "expiring": totals["expiring"], "generated": now.Unix()}
	if stamps, err := a.store.AdminFirstActivations(); err == nil {
		data["trend"] = workbenchActivations(now, stamps)
	}
	a.businessMu.Lock()
	book, bookErr := a.loadBook()
	a.businessMu.Unlock()
	if bookErr == nil {
		pending := 0
		for _, u := range users {
			f := book.Follow[u.ID]
			if u.Status == license.UserActive && u.Expires <= now.Add(7*24*time.Hour).Unix() && (f.Expires != u.Expires || f.At == 0) {
				pending++
			}
		}
		data["pending"] = pending
	} else {
		data["tasks_incomplete"] = true
	}
	if allowed(role, "GET", "orders") {
		if bookErr == nil {
			if snap, err := a.store.Snapshot(); err == nil {
				data["inventory"] = availableInventory(book, snap)
				data["threshold"] = book.Threshold
				if receipts, err := a.store.AdminReceipts(true); err == nil {
					_, confirmed := consolidate(joinSales(book, snap, nil), receipts, nil)
					data["revenue"] = workbenchRevenue(now, confirmed)
				}
			} else {
				data["tasks_incomplete"] = true
			}
		}
		if stats, err := a.store.CommerceStats(now); err == nil {
			data["unmatched"] = stats.Unmatched
			data["review"] = stats.Review
		} else {
			data["tasks_incomplete"] = true
		}
	}
	if allowed(role, "GET", "audit") {
		a.addLoginAlerts(data, now)
	}
	return data, nil
}
