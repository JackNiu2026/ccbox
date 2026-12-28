package workbench

import (
	"context"
	"encoding/hex"
	"fmt"
	"html"
	"net/http"
	"sync"
	"time"

	"github.com/sylvinus/agent-vm/internal/license"
)

const aliFramePath = "/api/account/alipay-frame/"

// A single short-lived reference per unlocked desktop. Never place the
// gateway signature in store JSON or local request paths.
type alipayFrame struct {
	mu                       sync.Mutex
	ticket, target, id, user string
	epoch                    context.Context
	until                    time.Time
}

func (f *alipayFrame) issue(epoch context.Context, target, id, user string, seconds int64) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ticket, f.target, f.id, f.user = randomToken(), target, id, user
	f.epoch = epoch
	f.until = time.Now().Add(time.Duration(min(seconds, 1800)) * time.Second)
	return f.ticket
}

func (f *alipayFrame) reconcile(user string, orders []license.Order) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ticket == "" {
		return
	}
	for _, o := range orders {
		if f.user == user && f.id == o.ID && o.Status == "pending" && o.PayChannel == "alipay" && time.Now().Before(f.until) {
			return
		}
	}
	f.ticket, f.target, f.id, f.user = "", "", "", ""
	f.epoch = nil
}

func validAlipayTicket(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func alipayFrameHeaders(h http.Header) {
	h.Set("Cache-Control", "no-store")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), clipboard-read=(), clipboard-write=()")
	h.Set("Content-Security-Policy", "default-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'; style-src 'unsafe-inline'; frame-src https://openapi.alipay.com https://cashier.alipay.com https://excashier.alipay.com https://render.alipay.com")
}

func (s *Server) serveAlipayFrame(w http.ResponseWriter, r *http.Request) {
	trusted := s.hasTrustedView(r)
	epoch, ok := s.account.accessFor(trusted, false)
	dest := r.Header.Get("Sec-Fetch-Dest")
	if !trusted || !ok || !s.localVMStorage() || s.desktopEntry || s.clientOnly || (dest != "" && dest != "iframe") {
		http.NotFound(w, r)
		return
	}
	f := &s.aliFrame
	f.mu.Lock()
	valid := equalSecret(r.PathValue("ticket"), f.ticket) && epoch == f.epoch && time.Now().Before(f.until)
	target := f.target
	f.mu.Unlock()
	if !valid || target == "" {
		http.NotFound(w, r)
		return
	}
	alipayFrameHeaders(w.Header())
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!doctype html><meta charset="utf-8"><style>body{margin:0;overflow:hidden;background:white}iframe{display:block;width:100vw;height:100vh;border:0}</style><iframe title="Alipay" sandbox="allow-forms allow-scripts allow-same-origin" referrerpolicy="no-referrer" src="%s"></iframe>`, html.EscapeString(target))
}
