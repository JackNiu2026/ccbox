package license

import (
	"encoding/json"
	"github.com/sylvinus/agent-vm/internal/payment"
	"time"
)

// Statement comparison is deliberately read-only. A difference must not
// directly grant or revoke a license.
type BillItem struct {
	Order       string
	Transaction string
	Amount      int
	Refund      bool
	Number      string
}

func (s *Store) AlipayDay(day time.Time) ([]BillItem, error) {
	if s.alipay == nil || s.sandbox {
		return nil, ErrPaymentUnavailable
	}
	merchant, app := s.alipay.Identity()
	rows, e := s.commerce.Query(`SELECT snapshot,coalesce(refund_no,'') FROM orders o JOIN native_attempts n ON o.id=n.order_id LEFT JOIN native_audits a ON a.order_id=o.id WHERE n.channel=? AND n.merchant=? AND n.app=? AND txn IS NOT NULL AND created<? AND (created>=? OR refund>0)`, payment.Alipay, merchant, app, day.AddDate(0, 0, 1).Unix(), day.Unix()-int64(OrderLifetime/time.Second))
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []BillItem
	same := func(ts int64) bool { return ts >= day.Unix() && ts < day.AddDate(0, 0, 1).Unix() }
	for rows.Next() {
		var data, number string
		var o Order
		if e = rows.Scan(&data, &number); e != nil {
			return nil, e
		}
		if json.Unmarshal([]byte(data), &o) != nil || o.Payment == nil || o.Payment.Channel != payment.Alipay {
			return nil, ErrShopData
		}
		p := o.Payment
		if same(p.PaidAt) {
			out = append(out, BillItem{Order: o.ID, Transaction: p.ID, Amount: p.Amount})
		}
		if same(p.RefundedAt) {
			out = append(out, BillItem{Order: o.ID, Transaction: p.ID, Amount: p.RefundFen, Refund: true, Number: number})
		}
	}
	return out, rows.Err()
}
