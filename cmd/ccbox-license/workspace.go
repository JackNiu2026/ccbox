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
			if v.Mock {
				v.Channel = "模拟支付"
			} else if p.Channel == "wechat" {
				v.Channel = "微信支付"
			}
			v.Paid = p.PaidAt
			v.Fee = int64(p.Amount)
			if p.RefundedAt > 0 {
				v.Refund = int64(p.RefundFen)
				v.Returned = p.RefundedAt
			}
			if p.Channel == "wechat" && p.Currency == "CNY" && p.ID != "" && p.Amount > 0 && p.PaidAt > 0 {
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
