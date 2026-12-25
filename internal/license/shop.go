package license

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/sylvinus/agent-vm/internal/host"
)

// Prices are integer CNY fen. Products have stable IDs and immutable delivery
// terms. The admin console changes only price and availability.
type Product struct {
	ID       string `json:"id"`
	Days     int    `json:"days"`
	Price    int    `json:"price_fen"`
	Enabled  bool   `json:"enabled"`
	Revision int    `json:"revision"`
}

func defaultProducts() []Product {
	return []Product{
		{ID: "ccbox-7d", Days: weeklyDays, Price: 3900, Enabled: true, Revision: 1},
		{ID: "ccbox-30d", Days: DefaultCodeDays, Price: 9900, Enabled: true, Revision: 1},
	}
}

type Order struct {
	ID      string  `json:"id"`
	Product Product `json:"product"`
	Created int64   `json:"created"`
	Status  string  `json:"status"`
}

var (
	ErrShopChanged        = errors.New("商品已更新或下架，请刷新后重新确认")
	ErrShopPrice          = errors.New("价格应在 0.01 至 999999.99 元之间")
	ErrShopRequest        = errors.New("订单请求无效")
	ErrPaymentUnavailable = errors.New("在线支付暂未开放")
)

// Keep purchase intents out of the signed entitlement ledger. A single shop
// lock serializes price checks and order creation across service processes.
func (s *Store) withProducts(fn func(string, []Product) error) error {
	dir := filepath.Join(s.dir, "shop")
	if err := host.EnsurePrivateDir(dir); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(dir, "shop.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = lockLedger(lock); err != nil {
		return err
	}
	products := defaultProducts()
	var saved []Product
	if err = readShopFile(filepath.Join(dir, "products.json"), &saved); err != nil {
		return err
	}
	for i, p := range products {
		for _, v := range saved {
			if v.ID != p.ID {
				continue
			}
			if v.Price < 1 || v.Price > 99999999 || v.Revision < 1 || v.Days != p.Days {
				return ErrShopPrice
			}
			products[i] = v
		}
	}
	return fn(dir, products)
}

func readShopFile(path string, out any) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

func (s *Store) Products() (products []Product, err error) {
	err = s.withProducts(func(_ string, items []Product) error { products = items; return nil })
	return
}

func (s *Store) UpdateProduct(id string, revision, price int, enabled bool) (before, after Product, err error) {
	if price < 1 || price > 99999999 {
		return before, after, ErrShopPrice
	}
	err = s.withProducts(func(dir string, products []Product) error {
		for i, p := range products {
			if p.ID != id || p.Revision != revision {
				continue
			}
			before = p
			p.Price, p.Enabled, p.Revision = price, enabled, p.Revision+1
			after, products[i] = p, p
			return writeLedger(dir, filepath.Join(dir, "products.json"), products)
		}
		return ErrShopChanged
	})
	return
}

// ShopOrders is called only with an authenticated AccountInfo.ID. No action
// here can issue a grant, extend an account, or accept a client payment result.
func (s *Store) ShopOrders(account, action, target string, revision int, now time.Time) ([]Order, error) {
	if raw, err := hex.DecodeString(account); err != nil || len(raw) != 16 {
		return nil, ErrShopRequest
	}
	orders := []Order{}
	err := s.withProducts(func(dir string, products []Product) error {
		path := filepath.Join(dir, account+".json")
		if err := readShopFile(path, &orders); err != nil {
			return err
		}
		switch action {
		case "list":
			return nil
		case "create":
			index := slices.IndexFunc(products, func(p Product) bool { return p.ID == target && p.Enabled && p.Revision == revision })
			if index < 0 {
				return ErrShopChanged
			}
			for _, order := range orders {
				if order.Status == "pending" && order.Product.ID == target {
					if order.Product.Revision != revision {
						return ErrShopChanged
					}
					return nil
				}
			}
			id, err := randomHex(12)
			if err != nil {
				return err
			}
			orders = append(orders, Order{ID: id, Product: products[index], Created: now.Unix(), Status: "pending"})
		case "cancel", "pay":
			index := slices.IndexFunc(orders, func(o Order) bool { return o.ID == target })
			if index < 0 {
				return ErrNotFound
			}
			if action == "pay" {
				// Reserved for a server-side payment session using the order snapshot.
				return ErrPaymentUnavailable
			}
			if orders[index].Status == "cancelled" {
				return nil
			}
			if orders[index].Status != "pending" {
				return ErrShopRequest
			}
			orders[index].Status = "cancelled"
		default:
			return ErrShopRequest
		}
		return writeLedger(dir, path, orders)
	})
	if err != nil {
		return nil, err
	}
	slices.Reverse(orders)
	// Keep outstanding orders visible even after many cancellations.
	recent := orders[:0]
	for i, o := range orders {
		if i < 50 || o.Status == "pending" {
			recent = append(recent, o)
		}
	}
	return recent, nil
}
