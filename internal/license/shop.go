package license

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/sylvinus/agent-vm/internal/host"
	"github.com/sylvinus/agent-vm/internal/supply"
)

const (
	LicenseProduct = "license"
	OwnProduct     = "own"
	PartnerProduct = "partner"
	OrderLifetime  = 30 * time.Minute
)

type Category struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Rank     int    `json:"rank"`
	Enabled  bool   `json:"enabled"`
	Revision int    `json:"revision"`
}

// Product is the public DTO. Never embed purchasing terms in a public order.
type Product struct {
	ID          string `json:"id"`
	Days        int    `json:"days,omitempty"`
	Price       int    `json:"price_fen"`
	Enabled     bool   `json:"enabled"`
	Revision    int    `json:"revision"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Category    string `json:"category"`
	Kind        string `json:"kind"`
	Rank        int    `json:"rank"`
}
type Binding struct {
	Spec    supply.Spec `json:"spec"`
	Ceiling int         `json:"ceiling_fen"`
}
type Catalog struct {
	Categories []Category         `json:"categories"`
	Products   []Product          `json:"products"`
	Bindings   map[string]Binding `json:"bindings"`
}

func defaultProducts() []Product {
	return []Product{
		{ID: "ccbox-7d", Days: weeklyDays, Price: 3900, Enabled: true, Revision: 1, Kind: LicenseProduct, Category: "licenses", Rank: 10},
		{ID: "ccbox-30d", Days: DefaultCodeDays, Price: 9900, Enabled: true, Revision: 1, Kind: LicenseProduct, Category: "licenses", Rank: 20},
	}
}

type Order struct {
	ID      string  `json:"id"`
	Product Product `json:"product"`
	Created int64   `json:"created"`
	Status  string  `json:"status"`
	Expires int64   `json:"expires"`
}

var (
	ErrShopChanged        = errors.New("商品或分类已更新，请刷新后重新确认")
	ErrShopPrice          = errors.New("价格应在 0.01 至 999999.99 元之间")
	ErrShopRequest        = errors.New("订单请求无效")
	ErrShopData           = errors.New("请检查名称、描述、分类、排序、采购限价和商品类型")
	ErrPaymentUnavailable = errors.New("在线支付暂未开放")
)

func readShopFile(path string, out any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return ErrShopData
	}
	return json.Unmarshal(data, out)
}

// A single interprocess lock makes catalog revisions and order snapshots atomic.
// The lock must never be held during an upstream HTTP request.
func (s *Store) withCatalog(fn func(string, *Catalog) error) error {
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
	var loaded *Catalog
	if err = readShopFile(filepath.Join(dir, "catalog.json"), &loaded); err != nil {
		return err
	}
	var c Catalog
	if loaded != nil {
		c = *loaded
		if len(c.Products) == 0 {
			return ErrShopData
		}
	} else {
		c = Catalog{Categories: []Category{{ID: "licenses", Name: "软件授权", Rank: 10, Enabled: true, Revision: 1}}, Products: defaultProducts(), Bindings: map[string]Binding{}}
		// Import price and visibility from the initial two-SKU store on first edit.
		var old []Product
		if err = readShopFile(filepath.Join(dir, "products.json"), &old); err != nil {
			return err
		}
		for i, p := range c.Products {
			for _, v := range old {
				if p.ID == v.ID {
					if v.Days != p.Days || v.Price < 1 || v.Price > 99999999 || v.Revision < 1 {
						return ErrShopData
					}
					c.Products[i].Price, c.Products[i].Enabled, c.Products[i].Revision = v.Price, v.Enabled, v.Revision
				}
			}
		}
	}
	if c.Bindings == nil || len(c.Categories) == 0 {
		return ErrShopData
	}
	slices.SortStableFunc(c.Categories, func(a, b Category) int { return a.Rank - b.Rank })
	slices.SortStableFunc(c.Products, func(a, b Product) int { return a.Rank - b.Rank })
	return fn(dir, &c)
}

func (s *Store) Catalog() (result Catalog, err error) {
	err = s.withCatalog(func(_ string, c *Catalog) error { result = *c; return nil })
	return
}
func (s *Store) Products() ([]Product, error) { c, err := s.Catalog(); return c.Products, err }
func (c Catalog) Listed(p Product) bool {
	return p.Enabled && slices.ContainsFunc(c.Categories, func(k Category) bool { return k.ID == p.Category && k.Enabled })
}
func validText(v string, n int) bool {
	return strings.TrimSpace(v) == v && utf8.RuneCountInString(v) <= n && strings.IndexFunc(v, unicode.IsControl) < 0
}

func (s *Store) SaveCategory(k Category) (Category, error) {
	err := s.withCatalog(func(dir string, c *Catalog) error {
		if k.Name == "" || !validText(k.Name, 24) || k.Rank < 0 || k.Rank > 9999 {
			return ErrShopData
		}
		for _, old := range c.Categories {
			if old.ID != k.ID && strings.EqualFold(old.Name, k.Name) {
				return ErrShopData
			}
		}
		if k.ID == "" {
			if len(c.Categories) >= 32 || k.Revision != 0 {
				return ErrShopData
			}
			id, err := randomHex(8)
			if err != nil {
				return err
			}
			k.ID = id
			k.Revision = 1
			c.Categories = append(c.Categories, k)
		} else {
			i := slices.IndexFunc(c.Categories, func(v Category) bool { return v.ID == k.ID && v.Revision == k.Revision })
			if i < 0 {
				return ErrShopChanged
			}
			k.Revision++
			c.Categories[i] = k
		}
		return writeLedger(dir, filepath.Join(dir, "catalog.json"), c)
	})
	return k, err
}

func (s *Store) SaveProduct(p Product, b *Binding) (before, after Product, err error) {
	err = s.withCatalog(func(dir string, c *Catalog) error {
		if p.Price < 1 || p.Price > 99999999 {
			return ErrShopPrice
		}
		i := slices.IndexFunc(c.Products, func(v Product) bool { return v.ID == p.ID })
		if p.ID == "" {
			if len(c.Products) >= 150 || p.Revision != 0 || p.Kind == LicenseProduct {
				return ErrShopData
			}
			id, err := randomHex(8)
			if err != nil {
				return err
			}
			p.ID = id
		} else {
			if i < 0 || c.Products[i].Revision != p.Revision {
				return ErrShopChanged
			}
			before = c.Products[i]
			if p.Kind == "" && before.Kind == LicenseProduct { // price-only editor from the first store release
				price, enabled := p.Price, p.Enabled
				p = before
				p.Price, p.Enabled = price, enabled
			}
			if p.Kind != before.Kind || p.Days != before.Days {
				return ErrShopData
			}
		}
		if !validText(p.Name, 64) || !validText(p.Description, 320) || p.Rank < 0 || p.Rank > 9999 ||
			!slices.ContainsFunc(c.Categories, func(k Category) bool { return k.ID == p.Category }) {
			return ErrShopData
		}
		if p.Kind != LicenseProduct && (p.Name == "" || p.Days != 0) {
			return ErrShopData
		}
		switch p.Kind {
		case PartnerProduct:
			if b == nil || !b.Spec.Valid() || b.Ceiling < 1 || b.Ceiling > p.Price {
				return ErrShopData
			}
			if old, ok := c.Bindings[p.ID]; ok {
				// Source identity is immutable so historical orders always point to the original variant.
				x, _ := json.Marshal(old.Spec)
				y, _ := json.Marshal(b.Spec)
				if !bytes.Equal(x, y) {
					return ErrShopData
				}
			}
			c.Bindings[p.ID] = *b
		case OwnProduct, LicenseProduct:
			if b != nil {
				return ErrShopData
			}
		default:
			return ErrShopData
		}
		p.Revision++
		if i < 0 {
			c.Products = append(c.Products, p)
		} else {
			c.Products[i] = p
		}
		after = p
		return writeLedger(dir, filepath.Join(dir, "catalog.json"), c)
	})
	return
}

func readOrders(path string, now time.Time) ([]Order, error) {
	orders := []Order{}
	if err := readShopFile(path, &orders); err != nil {
		return nil, err
	}
	for i := range orders {
		o := &orders[i]
		if o.Product.Kind == "" && o.Product.Days > 0 {
			o.Product.Kind = LicenseProduct
		}
		if o.Expires == 0 {
			o.Expires = o.Created + int64(OrderLifetime/time.Second)
		}
		if o.Status == "pending" && o.Expires <= now.Unix() {
			o.Status = "expired"
		}
	}
	return orders, nil
}

// Only authenticated account IDs are accepted. No operation here grants a license.
func (s *Store) ShopOrders(account, action, target string, revision int, now time.Time) ([]Order, error) {
	if raw, err := hex.DecodeString(account); err != nil || len(raw) != 16 {
		return nil, ErrShopRequest
	}
	var orders []Order
	err := s.withCatalog(func(dir string, c *Catalog) error {
		path := filepath.Join(dir, account+".json")
		var err error
		orders, err = readOrders(path, now)
		if err != nil {
			return err
		}
		switch action {
		case "list":
			return nil
		case "create":
			i := slices.IndexFunc(c.Products, func(p Product) bool { return p.ID == target && p.Revision == revision && c.Listed(p) })
			if i < 0 {
				return ErrShopChanged
			}
			for _, o := range orders {
				if o.Status == "pending" && o.Product.ID == target {
					if o.Product.Revision != revision {
						return ErrShopChanged
					}
					return nil
				}
			}
			id, err := randomHex(12)
			if err != nil {
				return err
			}
			orders = append(orders, Order{ID: id, Product: c.Products[i], Created: now.Unix(), Status: "pending", Expires: now.Add(OrderLifetime).Unix()})
		case "cancel", "pay":
			i := slices.IndexFunc(orders, func(o Order) bool { return o.ID == target })
			if i < 0 {
				return ErrNotFound
			}
			if action == "pay" {
				return ErrPaymentUnavailable
			}
			if orders[i].Status == "cancelled" {
				return nil
			}
			if orders[i].Status != "pending" {
				return ErrShopRequest
			}
			orders[i].Status = "cancelled"
		default:
			return ErrShopRequest
		}
		return writeLedger(dir, path, orders)
	})
	if err != nil {
		return nil, err
	}
	slices.Reverse(orders)
	recent := orders[:0]
	for i, o := range orders {
		if i < 50 || o.Status == "pending" {
			recent = append(recent, o)
		}
	}
	return recent, nil
}

type AdminOrder struct {
	Order
	Account string `json:"account"`
}

func (s *Store) AdminOrders(query, status string, offset int, now time.Time) ([]AdminOrder, int, error) {
	dir := filepath.Join(s.dir, "shop")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []AdminOrder{}, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	rows := []AdminOrder{}
	for _, e := range entries {
		id := strings.TrimSuffix(e.Name(), ".json")
		if len(id) != 32 || !strings.HasSuffix(e.Name(), ".json") || !e.Type().IsRegular() {
			continue
		}
		if _, err = hex.DecodeString(id); err != nil {
			continue
		}
		// Each account file is replaced atomically. Avoid holding the checkout lock for a scan.
		orders, err := readOrders(filepath.Join(dir, e.Name()), now)
		if err != nil {
			return nil, 0, err
		}
		for _, o := range orders {
			if (status == "" || o.Status == status) && (query == "" || strings.Contains(o.ID, query) || strings.Contains(id, query) || strings.Contains(o.Product.Name, query)) {
				rows = append(rows, AdminOrder{o, id})
			}
		}
	}
	slices.SortFunc(rows, func(a, b AdminOrder) int {
		if a.Created == b.Created {
			return strings.Compare(a.ID, b.ID)
		}
		if a.Created > b.Created {
			return -1
		}
		return 1
	})
	start := min(max(0, offset), len(rows))
	return rows[start:min(start+50, len(rows))], len(rows), nil
}
