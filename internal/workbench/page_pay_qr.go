package workbench

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/sylvinus/agent-vm/internal/license"
)

// Keep one validated image in memory. The renderer cannot supply an image,
// price or URL for the system browser. Locking the desktop revokes the handoff.
type browserQR struct {
	mu      sync.Mutex
	current *qrTicket
	open    func(string) error
}

type qrTicket struct {
	epoch, ctx             context.Context
	cancel                 context.CancelFunc
	user, id, channel, png string
	price                  int
	until                  time.Time
}

func (b *browserQR) reconcile(epoch context.Context, user string, orders []license.Order, now int64, target, png string) *qrTicket {
	b.mu.Lock()
	defer b.mu.Unlock()
	old := b.current
	if old == nil && png == "" {
		return nil
	}
	for _, order := range orders {
		if order.Product.Kind != license.LicenseProduct || order.Product.Price <= 0 || order.Status != "pending" || now <= 0 || order.Expires <= now || epoch.Err() != nil {
			continue
		}
		if png != "" && order.ID == target {
			if old != nil {
				old.cancel()
			}
			ctx, cancel := context.WithCancel(epoch)
			b.current = &qrTicket{
				epoch: epoch, ctx: ctx, cancel: cancel,
				user: user, id: order.ID, channel: order.PayChannel, png: png, price: order.Product.Price,
				until: time.Now().Add(time.Duration(min(order.Expires-now, 1800)) * time.Second),
			}
			return b.current
		}
		if png == "" && old != nil && old.epoch == epoch && old.user == user && old.id == order.ID &&
			old.price == order.Product.Price && old.channel == order.PayChannel && time.Now().Before(old.until) {
			return old
		}
	}
	if old != nil {
		old.cancel()
	}
	b.current = nil
	return nil
}

func (b *browserQR) launch(request context.Context, q *qrTicket) error {
	if err := request.Err(); err != nil {
		return err
	}
	open := b.open
	if open == nil {
		open = openBrowserURL
	}
	ctx, cancel := context.WithDeadline(q.ctx, q.until)
	defer cancel()
	stop := context.AfterFunc(request, cancel)
	defer stop()
	provider := "微信"
	if q.channel == "alipay" {
		provider = "支付宝"
	}
	// All interpolated fields are fixed labels, integers or validated base64.
	page := fmt.Sprintf(`<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>CCBox · %[1]s扫码支付</title>
<style>body{margin:0;min-height:100vh;display:grid;place-items:center;background:#f4f2ee;color:#191917;font:15px system-ui,sans-serif}
main{background:white;border-radius:20px;text-align:center;padding:24px;box-shadow:0 8px 32px #0001}h1{font-size:19px}strong{font-size:28px}img{display:block;max-width:100%%;height:auto;margin:auto}p{color:#57534e;line-height:1.7}</style>
<main><h1>CCBox · %[1]s扫码支付</h1><strong>¥%[2]d.%02[3]d</strong>
<img alt="%[1]s付款二维码" width="256" height="256" src="data:image/png;base64,%[4]s">
<p>请使用%[1]s扫一扫，核对金额后付款。<br>请返回 CCBox 查看订单状态，切勿重复付款。</p></main></html>`, provider, q.price/100, q.price%100, q.png)
	return openCheckoutPage(ctx, open, 12*time.Second, func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Length", strconv.Itoa(len(page)))
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		_, _ = w.Write([]byte(page))
	})
}
