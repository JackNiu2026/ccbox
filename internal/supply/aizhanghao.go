// Package supply implements the server-side merchant API. It is not a payment gateway.
package supply

import (
	"context"
	"crypto/md5" // Required by the merchant's wire protocol.
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/sylvinus/agent-vm/internal/host"
)

const origin = "https://www.aizhanghao.com/shared/"

var (
	ErrUnavailable = errors.New("供应商暂不可用，请核对商户配置、白名单和商品规格")
	ErrInvalid     = errors.New("商品编码、规格或报价无效")
	ErrUnknown     = errors.New("采购结果待核对，请按原请求号查单，禁止重复采购")
	digits         = regexp.MustCompile("^[0-9]+$")
	decimal        = regexp.MustCompile("^[0-9]{1,7}([.][0-9]{1,2}0*)?$")
	requestNo      = regexp.MustCompile("^[1-9][0-9]{17}$")
)

type Client struct {
	id, key string
	http    *http.Client
}

func FromEnv() (*Client, error) {
	id, file := os.Getenv("CCBOX_SUPPLY_APP_ID"), os.Getenv("CCBOX_SUPPLY_KEY_FILE")
	if id == "" && file == "" {
		return nil, nil
	}
	if !digits.MatchString(id) || len(id) > 32 || host.CheckPrivateFile(file) != nil {
		return nil, ErrUnavailable
	}
	data, err := os.ReadFile(file)
	key := strings.TrimSpace(string(data))
	if err != nil || key == "" || len(key) > 512 {
		return nil, ErrUnavailable
	}
	return &Client{id, key, &http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// PHP ksort + http_build_query + urldecode. Nested SKU names are submitted
// in the same stable order as the signature, including zeroes.
func (c *Client) post(ctx context.Context, path string, v url.Values, out any) error {
	if c == nil {
		return ErrUnavailable
	}
	if v == nil {
		v = url.Values{}
	}
	v.Set("app_id", c.id)
	for k := range v {
		if v.Get(k) == "" {
			v.Del(k)
		}
	}
	raw, err := url.QueryUnescape(v.Encode() + "&key=" + c.key)
	if err != nil {
		return ErrUnavailable
	}
	digest := md5.Sum([]byte(raw))
	v.Set("sign", hex.EncodeToString(digest[:]))
	req, err := http.NewRequestWithContext(ctx, "POST", origin+path, strings.NewReader(v.Encode()))
	if err != nil {
		return ErrUnavailable
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return ErrUnavailable
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
	var reply struct {
		Code json.Number
		Data json.RawMessage
	}
	if err != nil || len(b) > 4<<20 || json.Unmarshal(b, &reply) != nil || reply.Code != "200" || len(reply.Data) == 0 || string(reply.Data) == "null" || json.Unmarshal(reply.Data, out) != nil {
		return ErrUnavailable
	}
	return nil
}

type Spec struct {
	Code string            `json:"code"`
	Race string            `json:"race,omitempty"`
	SKU  map[string]string `json:"sku,omitempty"`
}

func (s Spec) Valid() bool {
	clean := func(x string) bool {
		return len(x) > 0 && len(x) <= 128 && strings.TrimSpace(x) == x && !strings.ContainsAny(x, "\r\n\x00")
	}
	if !clean(s.Code) || s.Race != "" && !clean(s.Race) || len(s.SKU) > 12 {
		return false
	}
	for k, v := range s.SKU {
		if !clean(k) || strings.ContainsAny(k, "[]") || !clean(v) {
			return false
		}
	}
	return true
}
func (s Spec) form(key string) url.Values {
	v := url.Values{key: {s.Code}, "race": {s.Race}}
	for k, x := range s.SKU {
		v.Set("sku["+k+"]", x)
	}
	return v
}

type Shop struct {
	Name    string      `json:"shopName"`
	Balance json.Number `json:"balance"`
}
type Item struct {
	Name string `json:"name"`
	Code string `json:"code"`
}
type Group struct {
	Name     string `json:"name"`
	Children []Item `json:"children"`
}
type Detail struct {
	Item
	Config    json.RawMessage `json:"config"`
	Selection json.RawMessage `json:"price_selection"`
	Widget    json.RawMessage `json:"widget"`
}
type Quote struct {
	Stock int `json:"stock"`
	Cost  int `json:"cost_fen"`
}

func (c *Client) Connect(ctx context.Context) (Shop, error) {
	var s Shop
	err := c.post(ctx, "authentication/connect", nil, &s)
	return s, err
}
func (c *Client) Items(ctx context.Context) ([]Group, error) {
	var groups []Group
	err := c.post(ctx, "commodity/items", nil, &groups)
	return groups, err
}
func (c *Client) Detail(ctx context.Context, code string) (Detail, error) {
	var d Detail
	if !(Spec{Code: code}).Valid() {
		return d, ErrInvalid
	}
	if err := c.post(ctx, "commodity/item", url.Values{"code": {code}}, &d); err != nil || d.Code != code {
		return Detail{}, ErrUnavailable
	}
	return d, nil
}
func fen(n json.Number) (int, error) {
	if !decimal.MatchString(n.String()) {
		return 0, ErrInvalid
	}
	whole, frac, _ := strings.Cut(n.String(), ".")
	return strconv.Atoi(whole + (frac + "00")[:2])
}
func (c *Client) Quote(ctx context.Context, s Spec) (Quote, error) {
	if !s.Valid() {
		return Quote{}, ErrInvalid
	}
	var inv struct{ Count json.Number }
	if err := c.post(ctx, "commodity/inventory", s.form("sharedCode"), &inv); err != nil {
		return Quote{}, err
	}
	count, err := strconv.Atoi(inv.Count.String())
	if err != nil || count < 0 {
		return Quote{}, ErrInvalid
	}
	v := s.form("code")
	v.Set("num", "1")
	v.Set("card_id", "0")
	var price struct{ Price json.Number }
	if err = c.post(ctx, "commodity/valuation", v, &price); err != nil {
		return Quote{}, err
	}
	cost, err := fen(price.Price)
	if err != nil || cost < 1 {
		return Quote{}, ErrInvalid
	}
	return Quote{count, cost}, nil
}

// Reconciliation never initiates a purchase. Do not expose delivery data
// through a catalog, an audit log, or an administrator's list of orders.
type Result struct {
	Found    bool        `json:"found"`
	Number   string      `json:"request_no"`
	Trade    string      `json:"trade_no"`
	Status   json.Number `json:"status"`
	Delivery json.Number `json:"delivery_status"`
	Secret   string      `json:"secret"`
}

func (c *Client) Reconcile(ctx context.Context, number string) (Result, error) {
	if !requestNo.MatchString(number) {
		return Result{}, ErrInvalid
	}
	var r Result
	if err := c.post(ctx, "commodity/queryByRequest", url.Values{"request_no": {number}}, &r); err != nil || !r.Found || r.Number != number || r.Trade == "" || r.Status == "" || r.Delivery == "" {
		return Result{}, ErrUnknown
	}
	if r.Status != "1" || r.Delivery != "1" {
		r.Secret = ""
	}
	return r, nil
}

// Unwired until a verified payment transaction and a persisted request number
// exist. There is deliberately no public or admin endpoint for spending funds.
func (c *Client) purchaseOnce(ctx context.Context, s Spec, number string, ceiling int) (Result, error) {
	if !requestNo.MatchString(number) || ceiling <= 0 {
		return Result{}, ErrInvalid
	}
	q, err := c.Quote(ctx, s)
	if err != nil || q.Stock < 1 || q.Cost > ceiling {
		return Result{}, ErrUnavailable
	}
	v := s.form("shared_code")
	v.Set("num", "1")
	v.Set("card_id", "0")
	var check json.RawMessage
	if err = c.post(ctx, "commodity/inventoryState", v, &check); err != nil {
		return Result{}, err
	}
	v.Set("device", "0")
	v.Set("request_no", number)
	var trade struct {
		TradeNo string
		Amount  json.Number
	}
	if err = c.post(ctx, "commodity/trade", v, &trade); err != nil || trade.TradeNo == "" {
		return Result{}, ErrUnknown
	}
	amount, err := fen(trade.Amount)
	if err != nil || amount != q.Cost {
		return Result{}, ErrUnknown
	}
	r, err := c.Reconcile(ctx, number)
	if err != nil || r.Trade != trade.TradeNo {
		return Result{}, ErrUnknown
	}
	return r, nil
}
