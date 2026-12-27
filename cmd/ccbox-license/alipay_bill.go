package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sylvinus/agent-vm/internal/license"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// Only follow a signed Alipay bill URL, never a URL provided by the admin.
// No redirects, archive extraction to disk, buyer details or download tokens in logs.
func (g *aliGateway) statement(ctx context.Context, date string) ([]license.BillItem, error) {
	r, err := g.call(ctx, "alipay.data.dataservice.bill.downloadurl.query", map[string]any{"bill_type": "trade", "bill_date": date})
	if err != nil {
		return nil, err
	}
	u, e := url.Parse(r["bill_download_url"])
	if e != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || !strings.HasSuffix(u.Hostname(), ".alipay.com") {
		return nil, errAli
	}
	req, e := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if e != nil {
		return nil, errAli
	}
	res, e := g.client.Do(req)
	if e != nil {
		return nil, errAli
	}
	defer res.Body.Close()
	data, e := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if e != nil || len(data) >= 8<<20 || res.StatusCode != 200 {
		return nil, errAli
	}
	return parseAliBill(data)
}

func parseAliBill(data []byte) ([]license.BillItem, error) {
	zr, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if e != nil || len(zr.File) > 12 {
		return nil, errAli
	}
	var out []license.BillItem
	found := false
	remaining := int64(24 << 20)
	for _, f := range zr.File {
		if !strings.HasSuffix(strings.ToLower(f.Name), ".csv") {
			continue
		}
		reader, e := f.Open()
		if e != nil {
			return nil, errAli
		}
		raw, e := io.ReadAll(io.LimitReader(reader, remaining))
		reader.Close()
		remaining -= int64(len(raw))
		if e != nil || remaining <= 0 {
			return nil, errAli
		}
		if !utf8.Valid(raw) {
			raw, e = simplifiedchinese.GBK.NewDecoder().Bytes(raw)
			if e != nil {
				return nil, errAli
			}
		}
		csvReader := csv.NewReader(bytes.NewReader(raw))
		csvReader.FieldsPerRecord = -1
		csvReader.LazyQuotes = true
		columns := map[string]int{}
		for {
			row, e := csvReader.Read()
			if e == io.EOF {
				break
			}
			if e != nil || len(row) == 0 {
				return nil, errAli
			}
			for i := range row {
				row[i] = strings.TrimSpace(strings.TrimPrefix(row[i], "\ufeff"))
			}
			if row[0] == "支付宝交易号" {
				for i, v := range row {
					columns[v] = i
				}
				for _, v := range []string{"商户订单号", "业务类型", "订单金额（元）"} {
					if _, ok := columns[v]; !ok {
						return nil, errAli
					}
				}
				found = true
				continue
			}
			if len(columns) == 0 || strings.HasPrefix(row[0], "#") || row[0] == "" {
				continue
			}
			get := func(name string) string {
				i, ok := columns[name]
				if !ok || i >= len(row) {
					return ""
				}
				return row[i]
			}
			id := get("商户订单号")
			// Shared merchant: only inspect CCBox's 24-hex order namespace.
			if !nativeOrderID.MatchString(id) {
				continue
			}
			item := license.BillItem{Order: id, Transaction: row[0]}
			switch get("业务类型") {
			case "交易", "支付", "收款":
			case "退款":
				item.Refund = true
				item.Number = get("商户退款单号")
			default:
				return nil, errAli
			}
			amount := get("订单金额（元）")
			if item.Refund {
				amount = strings.TrimPrefix(amount, "-")
			}
			item.Amount = aliFen(amount)
			if item.Amount <= 0 || !aliTrade.MatchString(item.Transaction) {
				return nil, errAli
			}
			out = append(out, item)
		}
	}
	if !found {
		return nil, errAli
	}
	return out, nil
}
func compareBill(local, remote []license.BillItem) []string {
	counts := map[license.BillItem]int{}
	for _, item := range local {
		counts[item]++
	}
	for _, item := range remote {
		counts[item]--
	}
	diff := map[string]bool{}
	for item, n := range counts {
		if n != 0 {
			diff[item.Order] = true
		}
	}
	ids := make([]string, 0, len(diff))
	for id := range diff {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
func (a *adminServer) alipayBill(r *http.Request, _ string) (any, error) {
	var in struct{ Date string }
	if err := decodeBody(r, &in); err != nil {
		return nil, err
	}
	day, e := time.ParseInLocation("2006-01-02", in.Date, aliZone)
	if e != nil || day.AddDate(0, 0, 1).After(a.now()) || a.ali == nil {
		return nil, badRequest("请选择已结束的支付宝账单日")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	remote, e := a.ali.statement(ctx, in.Date)
	if e != nil {
		return nil, badRequest("未能核实支付宝账单，请检查是否有交易、账单生成时间及下载权限。请勿将失败视为账平。")
	}
	local, e := a.store.AlipayDay(day)
	if e != nil {
		return nil, e
	}
	ids := compareBill(local, remote)
	a.audit.recordBy(actor(r), a.now(), "products.verify", "alipay_bill "+in.Date, clientAddress(r))
	return map[string]any{"local": len(local), "provider": len(remote), "differences": ids}, nil
}
