package supply

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func mock(t *testing.T, reply func(string, *http.Request) string) *Client {
	return &Client{id: "42", key: "demo", http: &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		if !strings.HasPrefix(r.URL.String(), origin) || r.Method != "POST" || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" || r.ParseForm() != nil {
			t.Fatal("invalid merchant request")
		}
		if r.Form.Get("app_id") != "42" || r.Form.Has("app_key") || len(r.Form.Get("sign")) != 32 {
			t.Fatal("merchant auth fields")
		}
		result := reply(strings.TrimPrefix(r.URL.String(), origin), r)
		if result == "" {
			return nil, context.DeadlineExceeded
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(result))}, nil
	})}}
}

func TestMerchantQuoteAndSignature(t *testing.T) {
	c := mock(t, func(path string, r *http.Request) string {
		switch path {
		case "commodity/inventory":
			if r.Form.Get("sharedCode") != "T+1" || r.Form.Get("sku[时长]") != "月付" {
				t.Fatal("wrong selection")
			}
			return `{"code":200,"data":{"count":"10"}}`
		case "commodity/valuation":
			if r.Form.Get("sign") != "a5b0661c2069695b654f9bb93591fbf8" {
				t.Fatal("signature mismatch")
			}
			return `{"code":200,"data":{"price":"3.1000"}}`
		}
		t.Fatal(path)
		return ""
	})
	result, err := c.Quote(t.Context(), Spec{Code: "T+1", Race: "标准", SKU: map[string]string{"时长": "月付"}})
	if err != nil || result.Cost != 310 || result.Stock != 10 {
		t.Fatal(result, err)
	}
	for _, x := range []string{"1.001", "-5", "1e4", "NaN", ""} {
		if _, err := fen(json.Number(x)); err == nil {
			t.Fatal(x)
		}
	}
}

func TestMerchantCatalog(t *testing.T) {
	c := mock(t, func(path string, r *http.Request) string {
		switch path {
		case "authentication/connect":
			return `{"code":200,"data":{"shopName":"test","balance":"99.00"}}`
		case "commodity/items":
			return `{"code":200,"data":[{"name":"group","children":[{"code":"A","name":"plan","extra":"hidden"}]}]}`
		case "commodity/item":
			return `{"code":200,"data":{"code":"A","name":"plan","price_selection":{"sku":[]}}}`
		}
		return ""
	})
	info, err := c.Connect(t.Context())
	if err != nil || info.Balance != "99.00" {
		t.Fatal(info, err)
	}
	groups, err := c.Items(t.Context())
	if err != nil || groups[0].Children[0].Code != "A" {
		t.Fatal(groups, err)
	}
	detail, err := c.Detail(t.Context(), "A")
	if err != nil || detail.Name != "plan" {
		t.Fatal(detail, err)
	}
	if _, err := c.Detail(t.Context(), "B"); err == nil {
		t.Fatal("wrong SKU")
	}
}

func TestTradeTimeoutRequiresReconciliation(t *testing.T) {
	const number = "123261103120000789"
	count := 0
	c := mock(t, func(path string, r *http.Request) string {
		switch path {
		case "commodity/inventory":
			return `{"code":200,"data":{"count":1}}`
		case "commodity/valuation":
			return `{"code":200,"data":{"price":3}}`
		case "commodity/inventoryState":
			return `{"code":200,"data":[]}`
		case "commodity/trade":
			count++
			if r.Form.Get("request_no") != number || r.Form.Get("device") != "0" || r.Form.Has("race") {
				t.Fatal("invalid trade")
			}
			return ""
		case "commodity/queryByRequest":
			if r.Form.Get("request_no") != number {
				t.Fatal("changed request number")
			}
			return `{"code":200,"data":{"found":true,"request_no":"123261103120000789","trade_no":"00099","status":1,"delivery_status":0,"secret":"never expose"}}`
		}
		t.Fatal(path)
		return ""
	})
	if _, err := c.purchaseOnce(t.Context(), Spec{Code: "X"}, number, 299); !errors.Is(err, ErrUnavailable) || count != 0 {
		t.Fatal("ceiling")
	}
	if _, err := c.purchaseOnce(t.Context(), Spec{Code: "X"}, number, 300); !errors.Is(err, ErrUnknown) || count != 1 {
		t.Fatal("timeout")
	}
	r, err := c.Reconcile(t.Context(), number)
	if err != nil || r.Secret != "" || r.Trade != "00099" || count != 1 {
		t.Fatal("unsafe reconciliation")
	}
}

func TestMerchantFailureIsClosed(t *testing.T) {
	c := mock(t, func(string, *http.Request) string {
		return `{"code":0,"msg":"sensitive diagnostic","data":{"stock":999}}`
	})
	if _, err := c.Connect(context.Background()); err != ErrUnavailable {
		t.Fatal(err)
	}
	if _, err := c.Reconcile(t.Context(), "123261103120000789"); err != ErrUnknown {
		t.Fatal(err)
	}
}
