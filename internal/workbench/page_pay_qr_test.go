package workbench

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sylvinus/agent-vm/internal/license"
)

func readCheckoutPage(link string) (string, error) {
	if !strings.HasPrefix(link, "http://127.0.0.1:") || len(link) > 125 || strings.Contains(link, "?") {
		return "", errors.New("invalid checkout link")
	}
	client := &http.Client{Timeout: 2 * time.Second}
	res, err := client.Get(link)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("Referrer-Policy") != "no-referrer" || !strings.Contains(res.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		return "", errors.New("invalid checkout response")
	}
	data, err := io.ReadAll(res.Body)
	return string(data), err
}

func TestCheckoutQRBinding(t *testing.T) {
	order := license.Order{ID: "one", PayChannel: "wechat", Status: "pending", Expires: 900, Product: license.Product{Kind: license.LicenseProduct, Price: 3900}}
	for _, change := range []string{"account", "epoch", "channel", "price", "expired", "paid", "missing", "lock"} {
		t.Run(change, func(t *testing.T) {
			var cache browserQR
			epoch, cancel := context.WithCancel(context.Background())
			defer cancel()
			orders := []license.Order{order}
			user := "buyer"
			q := cache.reconcile(epoch, user, orders, 1, order.ID, "fixture")
			if q == nil || cache.reconcile(epoch, user, orders, 2, "", "") != q {
				t.Fatal("lost current QR")
			}
			switch change {
			case "account":
				user = "another"
			case "epoch":
				epoch = context.Background()
			case "channel":
				orders[0].PayChannel = "alipay"
			case "price":
				orders[0].Product.Price++
			case "expired":
				orders[0].Expires = 3
			case "paid":
				orders[0].Status = "paid"
			case "missing":
				orders = nil
			case "lock":
				cancel()
			}
			if cache.reconcile(epoch, user, orders, 3, "", "") != nil || q.ctx.Err() == nil {
				t.Fatal("retained outdated QR")
			}
		})
	}
}

func TestCheckoutPageLocked(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if openCheckoutPage(ctx, func(string) error { t.Error("opened after lock"); return nil }, time.Second, func(w http.ResponseWriter) { t.Error("served after lock") }) == nil {
		t.Error("ignored lock")
	}
}
