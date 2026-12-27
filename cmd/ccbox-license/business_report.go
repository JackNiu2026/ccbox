package main

import (
	"cmp"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/sylvinus/agent-vm/internal/license"
)

type salesTotal struct {
	Orders   int   `json:"orders"`
	Renewals int   `json:"renewals"`
	Gross    int64 `json:"gross"`
	Refunds  int64 `json:"refunds"`
}

func (t *salesTotal) add(o sale) {
	t.Orders++
	t.Gross += o.Fee
	if o.Kind == "renew" {
		t.Renewals++
	}
}

type dailyBusiness struct {
	salesTotal
	Date       string `json:"date"`
	Registered int    `json:"registered"`
	Trials     int    `json:"trials"`
	Redeemed   int    `json:"redeemed"`
}
type saleView struct {
	Source      string `json:"source,omitempty"`
	State       string `json:"state,omitempty"`
	Product     string `json:"product,omitempty"`
	Price       int    `json:"price,omitempty"`
	Transaction string `json:"transaction,omitempty"`
	Created     int64  `json:"created,omitempty"`
	Mock        bool   `json:"mock,omitempty"`
	Duplicate   bool   `json:"duplicate,omitempty"`
	sale
	Batch    string `json:"batch"`
	Username string `json:"username"`
	Mismatch bool   `json:"mismatch"`
}

func joinSales(book businessBook, snapshot license.Snapshot, users []license.UserInfo) []saleView {
	codes := map[string]license.CodeInfo{}
	names := map[string]string{}
	for _, u := range users {
		names[u.ID] = u.Username
	}
	for _, c := range snapshot.Codes {
		codes[c.ID] = c
	}
	out := make([]saleView, 0, len(book.Sales))
	for _, o := range book.Sales {
		c := codes[o.Code]
		if o.Account == "" {
			o.Account = c.Account
		}
		mismatch := c.Account != "" && c.Account != o.Account
		out = append(out, saleView{sale: o, Batch: c.Batch, Username: names[o.Account], Mismatch: mismatch})
	}
	slices.SortStableFunc(out, func(x, y saleView) int { return cmp.Compare(y.Paid, x.Paid) })
	return out
}

func dayOf(sec int64) string { return time.Unix(sec, 0).In(businessZone).Format(time.DateOnly) }
func businessStats(now time.Time, book businessBook, snap license.Snapshot, users []license.UserInfo, facts license.AdminActivity, sales []saleView, windows ...reportWindow) map[string]any {
	now = now.In(businessZone)
	window := reportWindow{now.AddDate(0, 0, -29), 30}
	if len(windows) > 0 {
		window = windows[0]
	}
	days := make([]dailyBusiness, window.days)
	byDay := map[string]*dailyBusiness{}
	for i := range days {
		days[i].Date = window.start.AddDate(0, 0, i).Format(time.DateOnly)
		byDay[days[i].Date] = &days[i]
	}
	month := now.Format("2006-01")
	monthly := salesTotal{}
	channels := map[string]*salesTotal{}
	batches := map[string]*salesTotal{}
	for name := range book.Channels {
		channels[name] = &salesTotal{}
	}
	assigned := map[string]bool{}
	for _, v := range book.Sales {
		if v.Code != "" {
			assigned[v.Code] = true
		}
	}
	paid := map[string]int64{}
	recurring := map[string]bool{}
	for _, v := range sales {
		o := v.sale
		if o.Code != "" {
			assigned[o.Code] = true
		}
		day := dayOf(o.Paid)
		if d := byDay[day]; d != nil {
			d.add(o)
		}
		if strings.HasPrefix(day, month) {
			monthly.add(o)
		}
		if channels[o.Channel] == nil {
			channels[o.Channel] = &salesTotal{}
		}
		channels[o.Channel].add(o)
		channels[o.Channel].Refunds += o.Refund
		if v.Batch != "" {
			if batches[v.Batch] == nil {
				batches[v.Batch] = &salesTotal{}
			}
			batches[v.Batch].add(o)
			batches[v.Batch].Refunds += o.Refund
		}
		if o.Returned > 0 {
			returned := dayOf(o.Returned)
			if d := byDay[returned]; d != nil {
				d.Refunds += o.Refund
			}
			if strings.HasPrefix(returned, month) {
				monthly.Refunds += o.Refund
			}
		}
		if o.Account != "" && !v.Mismatch && o.Fee > o.Refund {
			paid[o.Account] = o.Paid // newest first, keep first purchase
			if o.Kind == "renew" {
				recurring[o.Account] = true
			}
		}
	}
	inventory := map[int]int{7: 0, 30: 0}
	for _, c := range snap.Codes {
		if c.Kind != license.KindCode {
			continue
		}
		if c.Status == license.StatusUnused && !assigned[c.ID] {
			inventory[c.DurationDays]++
		}
		if d := byDay[dayOf(c.Redeemed)]; d != nil && c.Redeemed > 0 {
			d.Redeemed++
		}
	}
	converted, linked := 0, 0
	for _, trial := range facts.Trials {
		if d := byDay[dayOf(trial.Issued)]; d != nil {
			d.Trials++
		}
		if validUserID(trial.Account) {
			linked++
			if first := paid[trial.Account]; first >= trial.Issued && first != 0 {
				converted++
			}
		}
	}
	active := [3]int{}
	platforms := map[string]int{}
	versions := map[string]int{}
	eligible, followed, activePaid := 0, 0, 0
	for _, u := range users {
		if d := byDay[dayOf(u.Created)]; d != nil {
			d.Registered++
		}
		if u.Status == license.UserActive {
			if paid[u.ID] > 0 {
				activePaid++
			}
			if u.Expires <= now.Add(7*24*time.Hour).Unix() {
				eligible++
				if book.Follow[u.ID].Expires == u.Expires {
					followed++
				}
			}
		}
		if version := book.Versions[u.ID]; version != "" {
			versions[version]++
		}
		seen := u.LastLogin
		for _, dev := range facts.Devices[u.ID] {
			seen = max(seen, dev.Seen)
			platform := "其他"
			switch strings.ToLower(dev.Platform) {
			case "win32", "windows":
				platform = "Windows"
			case "darwin", "macos":
				platform = "macOS"
			case "linux":
				platform = "Linux"
			}
			platforms[platform]++
		}
		for i, n := range []int{1, 7, 30} {
			if seen > 0 && seen <= now.Unix() && dayOf(seen) >= now.AddDate(0, 0, 1-n).Format(time.DateOnly) {
				active[i]++
			}
		}
	}
	return map[string]any{"days": days, "month": monthly, "channels": channels, "batches": batches, "inventory": inventory, "threshold": book.Threshold,
		"trials": len(facts.Trials), "linked": linked, "converted": converted, "buyers": len(paid), "active_paid": activePaid, "renewed": len(recurring), "users": len(users),
		"activity": active, "platforms": platforms, "versions": versions, "expiring": eligible, "followed": followed, "generated": now.Unix()}
}

func (a *adminServer) businessReport(r *http.Request, _ string) (any, error) {
	now := a.now()
	a.businessMu.Lock()
	book, err := a.loadBook()
	a.businessMu.Unlock()
	if err != nil {
		return nil, err
	}
	users, err := a.store.Users(now)
	if err != nil {
		return nil, err
	}
	snap, err := a.store.Snapshot()
	if err != nil {
		return nil, err
	}
	sales := joinSales(book, snap, users)
	q := r.URL.Query()
	text := strings.TrimSpace(q.Get("q"))
	page, size := pageParams(r)
	switch strings.TrimPrefix(r.URL.Path, adminPrefix+"api/") {
	case "sales":
		if q.Get("scope") == "all" || q.Get("scope") == "refunds" {
			return a.unified(r, book, sales, users)
		}
		rows := slices.DeleteFunc(sales, func(v saleView) bool {
			return q.Get("channel") != "" && v.Channel != q.Get("channel") || q.Get("kind") != "" && v.Kind != q.Get("kind") || q.Get("status") == "refunded" && v.Refund == 0 || q.Get("status") == "paid" && v.Refund > 0 || !contains(strings.Join([]string{v.ID, v.Username, v.Account, v.Code, v.Batch}, " "), text)
		})
		result := paginate(rows, page, size)
		result["channels"] = book.Channels
		result["threshold"] = book.Threshold
		return result, nil
	case "reminders":
		type reminder struct {
			ID       string   `json:"id"`
			Username string   `json:"username"`
			Expires  int64    `json:"expires"`
			Follow   followUp `json:"follow"`
		}
		rows := []reminder{}
		for _, u := range users {
			if u.Status != license.UserActive || u.Expires > now.Add(7*24*time.Hour).Unix() {
				continue
			}
			f := book.Follow[u.ID]
			if f.Expires != u.Expires {
				f = followUp{}
			}
			if q.Get("pending") == "1" && f.At != 0 {
				continue
			}
			rows = append(rows, reminder{u.ID, u.Username, u.Expires, f})
		}
		slices.SortFunc(rows, func(x, y reminder) int {
			if x.Expires == y.Expires {
				return cmp.Compare(x.ID, y.ID)
			}
			return cmp.Compare(x.Expires, y.Expires)
		})
		return paginate(rows, page, size), nil
	case "search":
		if formattedCode.MatchString(strings.ReplaceAll(text, "-", "")) {
			return nil, badRequest("完整激活码请使用专用查询")
		}
		if len([]rune(text)) < 2 || len(text) > 128 {
			return nil, badRequest("请至少输入两个字符")
		}
		type hit struct {
			Type    string `json:"type"`
			Label   string `json:"label"`
			ID      string `json:"id"`
			Account string `json:"account,omitempty"`
		}
		hits := []hit{}
		add := func(kind, label, id, account string) {
			if contains(label+" "+id+" "+account, text) {
				hits = append(hits, hit{kind, label, id, account})
			}
		}
		if allowed(actorRole(r), "GET", "orders") {
			records, err := a.store.AdminReceipts(false)
			if err != nil {
				return nil, err
			}
			for _, rec := range records {
				label := rec.ID + " · " + rec.Name
				if rec.Payment != nil && contains(rec.Payment.ID, text) {
					hits = append(hits, hit{"client", label, rec.ID, rec.Account})
				} else {
					add("client", label, rec.ID, rec.Account)
				}
			}
		}
		for _, o := range sales {
			add("sales", o.ID+" · "+o.Channel+" "+o.Username, o.ID, o.Account)
		}
		for _, u := range users {
			add("users", u.Username, u.ID, u.ID)
		}
		for _, b := range snap.Batches {
			add("batches", b.Note, b.ID, "")
		}
		for _, c := range snap.Codes {
			if c.Kind == license.KindCode {
				add("codes", "尾号 "+c.Hint, c.ID, c.Account)
			}
		}
		for _, d := range deviceRows(snap, now) {
			add("devices", "授权设备", d.Device, "")
		}
		facts, err := a.store.AdminActivity()
		if err != nil {
			return nil, err
		}
		for id, devices := range facts.Devices {
			for _, d := range devices {
				add("users", "绑定设备 "+d.ID, id, id)
			}
		}
		slices.SortFunc(hits, func(x, y hit) int { return cmp.Compare(x.Type+x.ID+x.Label, y.Type+y.ID+y.Label) })
		return paginate(hits, page, size), nil
	default:
		facts, err := a.store.AdminActivity()
		if err != nil {
			return nil, err
		}
		window, err := windowFor(r, now)
		if err != nil {
			return nil, err
		}
		receipts, err := a.store.AdminReceipts(true)
		if err != nil {
			return nil, err
		}
		_, confirmed := consolidate(sales, receipts, users)
		data := businessStats(now, book, snap, users, facts, confirmed, window)
		stats, err := a.store.CommerceStats(now)
		if err != nil {
			return nil, err
		}
		data["unmatched"] = stats.Unmatched
		data["review"] = stats.Review
		// Inventory is assigned by the original external register, even on duplicate receipts.
		data["catalog_enabled"] = a.store.NativeEnabled()
		entries, auditErr := a.audit.read(5000)
		failures := 0
		for _, e := range entries {
			if e.Action == "login.failed" && e.Time >= now.Add(-24*time.Hour).Unix() {
				failures++
			}
		}
		data["login_failures"] = failures
		data["audit_ok"] = auditErr == nil
		data["sandbox"] = a.store.MockPayments()
		return data, nil
	}
}

func (a *adminServer) customerSummary(u license.UserInfo, canViewStore bool) (map[string]any, error) {
	a.businessMu.Lock()
	book, err := a.loadBook()
	a.businessMu.Unlock()
	if err != nil {
		return nil, err
	}
	snap, err := a.store.Snapshot()
	if err != nil {
		return nil, err
	}
	facts, err := a.store.AdminActivity()
	if err != nil {
		return nil, err
	}
	var total salesTotal
	var codes []license.CodeInfo
	for _, c := range snap.Codes {
		if c.Account == u.ID && c.Kind == license.KindCode {
			codes = append(codes, c)
		}
	}
	slices.SortFunc(codes, func(a, b license.CodeInfo) int { return cmp.Compare(b.Redeemed, a.Redeemed) })
	var receipts []license.AdminReceipt
	if canViewStore {
		receipts, err = a.store.AdminReceipts(false)
		if err != nil {
			return nil, err
		}
	}
	rows, real := consolidate(joinSales(book, snap, nil), receipts, nil)
	rows = slices.DeleteFunc(rows, func(v saleView) bool { return v.Account != u.ID })
	for _, v := range real {
		if v.Account == u.ID && !v.Mismatch {
			total.add(v.sale)
			total.Refunds += v.Refund
		}
	}
	var trial int64
	for _, t := range facts.Trials {
		if t.Account == u.ID {
			trial = t.Issued
			break
		}
	}
	f := book.Follow[u.ID]
	if f.Expires != u.Expires {
		f = followUp{}
	}
	return map[string]any{"orders": rows[:min(len(rows), 10)], "codes": codes[:min(len(codes), 10)], "version": book.Versions[u.ID], "totals": total, "trial": trial, "follow": f}, nil
}
