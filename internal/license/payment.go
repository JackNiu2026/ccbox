package license

import (
	"crypto/ed25519"
	"errors"
	"os"
	"time"

	"github.com/sylvinus/agent-vm/internal/payment"
)

// NewPaymentSandbox never accepts a signing key or reuses an existing ledger.
// Even an accidentally exposed sandbox cannot sign a production grant.
func NewPaymentSandbox(parent string) (*Store, ed25519.PublicKey, error) {
	public, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		return nil, nil, err
	}
	dir, err := os.MkdirTemp(parent, "ccbox-payment-")
	if err != nil {
		return nil, nil, err
	}
	return &Store{dir: dir, key: key, sandbox: true}, public, nil
}

func (s *Store) MockPayments() bool { return s.sandbox }

// Payment is a server-issued receipt, never decoded from a checkout request.
type Payment struct {
	RefundFen    int    `json:"refund_fen,omitempty"`
	ID           string `json:"id"`
	Channel      string `json:"channel"`
	Amount       int    `json:"amount_fen"`
	Currency     string `json:"currency"`
	PaidAt       int64  `json:"paid_at"`
	GrantedUntil int64  `json:"granted_until"`
	RefundedAt   int64  `json:"refunded_at,omitempty"`
}

type purchaseRecord struct {
	PreviousExpiry int64   `json:"previous_expiry"`
	Account        string  `json:"account"`
	Product        Product `json:"product"`
	Receipt        Payment `json:"receipt"`
}

func licenseSKU(p Product) bool {
	return p.Kind == LicenseProduct && p.Price > 0 && p.Price <= 99999999 &&
		((p.ID == "ccbox-7d" && p.Days == weeklyDays) || (p.ID == "ccbox-30d" && p.Days == DefaultCodeDays))
}

// PayLicense is intentionally unavailable without the isolated sandbox and
// its transaction database. The client never reports an amount or success.
func (s *Store) PayLicense(token, device, account, target, channel string, now time.Time) error {
	if !s.sandbox || s.commerce == nil || channel != payment.Mock {
		return ErrPaymentUnavailable
	}
	return s.withCatalog(func(_ string, c *Catalog) error {
		if c.Paused {
			return ErrPaymentUnavailable
		}
		o, err := s.order(account, target)
		if err != nil {
			return err
		}
		info, err := s.Account(token, device, now)
		if err != nil {
			return err
		}
		if info.ID != account {
			return ErrSession
		}
		switch o.Status {
		case "paid":
			return nil
		case "processing":
			return s.deliverLocked(account, o, now)
		case "pending":
		default:
			return ErrShopRequest
		}
		if o.Expires <= now.Unix() || o.Created > now.Unix() {
			return ErrShopRequest
		}
		if !licenseSKU(o.Product) && o.Product.Kind != OwnProduct && o.Product.Kind != PartnerProduct {
			return ErrPaymentUnavailable
		}
		intent := payment.Intent{Channel: channel, Merchant: "ccbox-sandbox", Order: o.ID, AmountFen: o.Product.Price, Currency: "CNY", Expires: o.Expires}
		result := payment.Simulate(intent, now.Unix())
		if !intent.Accepts(result) {
			return ErrShopData
		}
		o.Payment = &Payment{ID: result.Transaction, Channel: result.Channel, Amount: result.AmountFen, Currency: result.Currency, PaidAt: result.PaidAt}
		o.Status, o.Fulfillment = "processing", "queued"
		if err = s.transition(o, "captured", now); err != nil {
			return err
		}
		return s.deliverLocked(account, o, now)
	})
}

// Persist the payment before delivery. Retrying after either durable write
// uses the same order id, even after the user-visible history is truncated.
func (s *Store) deliverLocked(account string, o Order, now time.Time) error {
	if o.Payment == nil || o.Payment.Amount != o.Product.Price || o.Payment.Currency != "CNY" {
		return ErrShopData
	}
	label := "模拟支付"
	if !s.sandbox {
		if s.Provider(o.Payment.Channel).gateway == nil || !licenseSKU(o.Product) || o.Payment.ID == "" || o.Payment.PaidAt < o.Created || o.Payment.PaidAt >= o.Expires {
			return ErrShopData
		}
		label = "微信支付"
		if o.Payment.Channel == payment.Alipay {
			label = "支付宝支付"
		}
	} else if o.Payment.ID != "mock_"+o.ID || o.Payment.Channel != payment.Mock {
		return ErrShopData
	}
	if licenseSKU(o.Product) {
		_, err := s.changeUser(account, now, func(state *ledger, u *userRecord) (bool, error) {
			if prior, ok := state.Purchases[o.ID]; ok {
				if prior.Account != account || prior.Product != o.Product || prior.Receipt.Channel != o.Payment.Channel || prior.Receipt.ID != o.Payment.ID || prior.Receipt.RefundedAt != 0 {
					return false, ErrShopData
				}
				o.Payment = &prior.Receipt
				return false, nil
			}
			if u.Disabled != 0 {
				return false, ErrAccountOff
			}
			previous := u.Expires
			u.extend(now, int64(o.Product.Days)*86400, SourceShop, o.ID, label)
			o.Payment.GrantedUntil = u.Expires
			if state.Purchases == nil {
				state.Purchases = map[string]purchaseRecord{}
			}
			state.Purchases[o.ID] = purchaseRecord{PreviousExpiry: previous, Account: account, Product: o.Product, Receipt: *o.Payment}
			return true, nil
		})
		if err != nil {
			return err
		}
	} else if o.Product.Kind == PartnerProduct || o.Product.Kind == OwnProduct {
		// Sandbox references have no redemption value and never contact a vendor.
		o.Delivery = "DEMO-" + o.ID
	} else {
		return ErrShopData
	}
	o.Status, o.Fulfillment = "paid", "delivered"
	return s.transition(o, "delivered", now)
}

func (s *Store) resumeLocked(now time.Time) error {
	if _, err := s.commerce.Exec("UPDATE orders SET status=CASE WHEN EXISTS(SELECT 1 FROM native_attempts WHERE order_id=orders.id AND closed=0) THEN 'checking' ELSE 'expired' END WHERE status='pending' AND expires<=?", now.Unix()); err != nil {
		return err
	}
	if !s.sandbox {
		return nil
	}
	rows, err := s.queryOrders("status IN ('processing','refunding')", nil, 0)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.Status == "processing" {
			err = s.deliverLocked(row.Account, row.Order, now)
		} else {
			err = s.reverseLocked(row.Account, row.Order, now)
		}
		if err != nil {
			if !errors.Is(err, ErrAccountOff) && !errors.Is(err, ErrShopData) && !errors.Is(err, ErrShopRequest) && !errors.Is(err, ErrNotFound) {
				return err
			}
			row.Status = "exception"
			if err = s.transition(row.Order, "manual_review", now); err != nil {
				return err
			}
		}
	}
	return nil
}

// RefundEstimate is a read-only preview. Recompute it from the ledger when
// the user submits a request, even if the preview was issued seconds ago.
func (o Order) RefundEstimate(expiry int64, now time.Time) int {
	if o.Status != "paid" || o.AfterSale != "" || o.Payment == nil || o.Payment.Channel != payment.Mock {
		return 0
	}
	if o.Product.Kind == PartnerProduct || o.Product.Kind == OwnProduct {
		return o.Payment.Amount
	}
	if !licenseSKU(o.Product) || expiry != o.Payment.GrantedUntil {
		return 0
	}
	duration := int64(o.Product.Days)
	days := min(duration, max(int64(0), (expiry-now.Unix())/86400))
	return int((int64(o.Payment.Amount)*days + duration/2) / duration)
}

func (s *Store) RequestRefund(token, device, account, target string, now time.Time) error {
	if !s.sandbox || s.commerce == nil {
		return ErrPaymentUnavailable
	}
	return s.withCatalog(func(_ string, _ *Catalog) error {
		o, err := s.order(account, target)
		if err != nil {
			return err
		}
		user, err := s.Account(token, device, now)
		if err != nil {
			return err
		}
		if user.ID != account {
			return ErrSession
		}
		if o.Status == "review" {
			return nil
		}
		amount := o.RefundEstimate(user.Expires, now)
		if amount <= 0 {
			return ErrShopRequest
		}
		o.Status, o.AfterSale, o.Payment.RefundFen = "review", "requested", amount
		return s.transition(o, "refund_requested", now)
	})
}

func (s *Store) ReviewRefund(account, target string, approve bool, now time.Time) error {
	if !s.sandbox || s.commerce == nil {
		return ErrPaymentUnavailable
	}
	return s.withCatalog(func(_ string, _ *Catalog) error {
		o, err := s.order(account, target)
		if err != nil {
			return err
		}
		if approve && o.Status == "refunded" || !approve && o.AfterSale == "denied" {
			return nil
		}
		if o.Status != "review" || o.Payment == nil {
			return ErrShopRequest
		}
		if !approve {
			o.Status, o.AfterSale, o.Payment.RefundFen = "paid", "denied", 0
			return s.transition(o, "refund_denied", now)
		}
		// A new code or renewal may have been applied while review was pending.
		// Leave the request reviewable in that case. reverseLocked also checks
		// inside the ledger lock to protect against concurrent grants.
		if licenseSKU(o.Product) {
			user, err := s.User(account, now)
			if err != nil {
				return err
			}
			if user.Expires != o.Payment.GrantedUntil {
				return ErrShopRequest
			}
		}
		o.Status, o.AfterSale = "refunding", "approved"
		if err = s.transition(o, "approved", now); err != nil {
			return err
		}
		return s.reverseLocked(account, o, now)
	})
}

func (s *Store) reverseLocked(account string, o Order, now time.Time) error {
	if o.Payment == nil || o.Payment.RefundFen <= 0 || o.Payment.RefundFen > o.Payment.Amount {
		return ErrShopData
	}
	if licenseSKU(o.Product) {
		_, err := s.changeUser(account, now, func(state *ledger, u *userRecord) (bool, error) {
			rec, ok := state.Purchases[o.ID]
			if !ok || rec.Account != account || rec.Receipt.ID != o.Payment.ID {
				return false, ErrShopData
			}
			if rec.Receipt.RefundedAt != 0 {
				o.Payment = &rec.Receipt
				return false, nil
			}
			if rec.Receipt.GrantedUntil != u.Expires {
				return false, ErrShopRequest
			}
			cut := max(now.Unix(), rec.PreviousExpiry)
			if cut < u.Expires {
				u.extend(now, cut-u.Expires, SourceShop, o.ID, "模拟退款")
			}
			o.Payment.RefundedAt = now.Unix()
			rec.Receipt = *o.Payment
			state.Purchases[o.ID] = rec
			return true, nil
		})
		if err != nil {
			return err
		}
	} else {
		o.Payment.RefundedAt = now.Unix()
	}
	o.Status, o.AfterSale, o.Fulfillment, o.Delivery = "refunded", "refunded", "reversed", ""
	return s.transition(o, "refunded", now)
}
