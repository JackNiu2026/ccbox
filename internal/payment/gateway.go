// Package payment describes the trusted boundary between checkout and a
// payment provider.
package payment

import (
	"context"
	"errors"
	"net/http"
)

const (
	Mock   = "mock"
	WeChat = "wechat"
	Alipay = "alipay"
)

// RefundFailure contains only allowlisted reasons from a verified provider
// response. Never send arbitrary gateway messages to an operator or client.
type RefundFailure string

const (
	RefundBalance    RefundFailure = "refund_balance"
	RefundPermission RefundFailure = "refund_permission"
	RefundLimit      RefundFailure = "refund_amount"
	RefundTradeState RefundFailure = "refund_trade_state"
	RefundPending    RefundFailure = "refund_check"
)

func (e RefundFailure) Error() string {
	switch e {
	case RefundBalance:
		return "支付宝商户可退款余额不足，请补足余额后在原订单重试"
	case RefundPermission:
		return "支付宝退款权限不足，请核对应用签约和接口权限"
	case RefundLimit:
		return "退款金额异常，请核对可退金额和历史退款记录"
	case RefundTradeState:
		return "支付宝交易状态不允许退款，请核对原交易状态和退款期限"
	default:
		return "退款尚未核实，请先重新查单，不要在其他渠道重复退款"
	}
}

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

// ErrPrecreateDenied is reserved for an authenticated precreate refusal.
// A timeout, bad signature or indeterminate result must not permit fallback.
var ErrPrecreateDenied = errors.New("支付宝未授权扫码收款，请联系商家或选择其他支付方式")

type Checkout struct {
	QRCodeURL  string // WeChat Native or Alipay precreate
	CashierURL string // Alipay page pay
}

// Intent is taken exclusively from the persisted order and merchant config.
type Intent struct {
	AlipayPrecreate                    bool
	AlipayEmbed                        bool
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
