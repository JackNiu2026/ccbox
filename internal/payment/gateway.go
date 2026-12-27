// Package payment describes the trusted boundary between checkout and a
// payment provider.
package payment

import (
	"context"
	"net/http"
)

const (
	Mock   = "mock"
	WeChat = "wechat"
	Alipay = "alipay"
)

// Native is implemented only by server-side adapters. Never perform provider I/O
// inside a catalog or entitlement transaction. A verified notification only
// identifies an order to query, it does not itself authorize fulfillment.
type Native interface {
	Identity() (merchant, appID string)
	Create(context.Context, Intent) (Checkout, error)
	Query(ctx context.Context, orderID string) (Settlement, error)
	Close(ctx context.Context, orderID string) error
}

type Gateway interface {
	Native
	VerifyNotification(headers http.Header, rawBody []byte) (orderID, eventID string, err error)
}

// RefundLookup can only verify existing refunds. It cannot initiate a transfer.
type RefundLookup interface {
	LookupRefund(context.Context, string) (RefundReceipt, error)
}
type OrderRefundLookup interface {
	OrderRefund(ctx context.Context, orderID, number string) (RefundReceipt, error)
}
type RefundReceipt struct {
	Order, Transaction, Number, ID, Currency, Status string
	Total, Amount                                    int64
	Completed                                        int64
}

// Refunds require a separate approval and reconciliation flow.
type Refunder interface {
	Refund(ctx context.Context, transactionID, refundID string, amountFen int) error
}

type Checkout struct {
	QRCodeURL  string // WeChat Native
	CashierURL string // Alipay page pay
}

// Intent is taken exclusively from the persisted order and merchant config.
type Intent struct {
	Description                        string
	Channel, Merchant, Order, Currency string
	AmountFen                          int
	Expires                            int64
}

// Settlement comes from a verified provider query or the isolated simulator.
type Settlement struct {
	AppID, State                                    string
	Channel, Merchant, Order, Currency, Transaction string
	AmountFen                                       int
	PaidAt                                          int64
	Success                                         bool
}

// Accepts permits automatic delivery only. Late or mismatched real payments
// must be retained for reconciliation, never silently discarded.
func (i Intent) Accepts(s Settlement) bool {
	return s.Success && s.Transaction != "" && s.PaidAt > 0 && s.PaidAt < i.Expires &&
		i.Channel != "" && i.Channel == s.Channel && i.Merchant != "" && i.Merchant == s.Merchant &&
		i.Order != "" && i.Order == s.Order && i.Currency == "CNY" && i.Currency == s.Currency &&
		i.AmountFen > 0 && i.AmountFen == s.AmountFen
}

// Simulate cannot produce a settlement for a real merchant or channel.
func Simulate(i Intent, now int64) Settlement {
	return Settlement{Channel: Mock, Merchant: "ccbox-sandbox", Order: i.Order, Currency: "CNY",
		Transaction: "mock_" + i.Order, AmountFen: i.AmountFen, PaidAt: now, Success: i.Channel == Mock}
}
