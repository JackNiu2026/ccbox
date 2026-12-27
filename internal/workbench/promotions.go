package workbench

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/sylvinus/agent-vm/internal/promotion"
)

// Only the trusted local UI can request a handoff. The desktop accepts no
// destination from the renderer and sends no device or account credentials.
func (s *Server) servicePromotions(w http.ResponseWriter, r *http.Request) {
	s.promotionRequest(w, r, openPagePay)
}

func (s *Server) promotionRequest(w http.ResponseWriter, r *http.Request, launch func(string) error) {
	w.Header().Set("Cache-Control", "no-store")
	trusted := s.hasTrustedView(r)
	epoch, ok := s.account.accessFor(trusted, false)
	if !trusted || !ok || !s.localVMStorage() || s.desktopEntry || s.clientOnly {
		http.Error(w, "请在本机解锁后使用", 403)
		return
	}
	var in struct{ Action, Target, Domain, ID string }
	if !readJSON(w, r, &in, 1024) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	body := map[string]string{"action": in.Action, "target": in.Target}
	switch in.Action {
	case "list":
		var feed promotion.Feed
		if e := onlineCall(ctx, promotion.Endpoint, "", body, &feed); e != nil || len(feed.Cards) > 2 || epoch.Err() != nil {
			feed = promotion.Feed{Cards: []promotion.Card{}}
		}
		for i, c := range feed.Cards {
			if !promotion.ValidDomain(c.Domain) || c.ID == "" || c.Ticket == "" || len(c.Logo) > 64<<10 || c.Logo != "" && !strings.HasPrefix(c.Logo, "data:image/png;base64,") {
				feed.Cards = feed.Cards[:i]
				break
			}
		}
		jsonReply(w, feed)
		return
	case "view":
		_ = onlineCall(ctx, promotion.Endpoint, "", body, nil)
	case "open":
		var dest struct{ URL, Domain, ID string }
		if in.ID == "" || in.Target == "" || onlineCall(ctx, promotion.Endpoint, "", body, &dest) != nil || dest.ID != in.ID || dest.Domain != in.Domain || !promotion.ValidTarget(dest.URL, in.Domain) || epoch.Err() != nil || ctx.Err() != nil {
			http.Error(w, "推广已发生变化或暂时不可用，请刷新后重试", 409)
			return
		}
		if launch(dest.URL) != nil {
			http.Error(w, "未能确认外部网站已打开，请检查默认浏览器", 502)
			return
		}
	default:
		http.Error(w, "不支持此操作", 400)
		return
	}
	jsonReply(w, struct{}{})
}
