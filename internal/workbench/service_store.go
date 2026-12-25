package workbench

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/sylvinus/agent-vm/internal/license"
)

// Only the local unlocked desktop may use the host account session. Browsing
// the catalog sends neither a bearer token nor a device identifier.
func (s *Server) serviceStore(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	trusted := s.hasTrustedView(r)
	if _, ok := s.account.accessFor(trusted, false); !trusted || !ok || !s.localVMStorage() || s.desktopEntry || s.clientOnly {
		http.Error(w, "请在本机 CCBox 窗口解锁后打开服务中心", http.StatusForbidden)
		return
	}
	var reply struct {
		Categories []license.Category `json:"categories"`
		Products   []license.Product  `json:"products"`
		Orders     []license.Order    `json:"orders"`
		Expires    int64              `json:"account_expires"`
	}
	if r.Method == http.MethodGet {
		if err := onlineCall(r.Context(), "/v1/account/catalog", "", map[string]string{}, &reply); err != nil {
			requestError(w, errors.New("商品目录暂不可用，请稍后重试"))
			return
		}
		jsonReply(w, reply)
		return
	}
	if !s.onlineEnabled() {
		requestError(w, errOnlineDisabled)
		return
	}
	var in struct {
		Action   string `json:"action"`
		Username string `json:"username"`
		Target   string `json:"target"`
		Revision int    `json:"revision"`
	}
	if !readJSON(w, r, &in, 1024) {
		return
	}
	body := map[string]string{"action": in.Action, "target": in.Target, "revision": strconv.Itoa(in.Revision), "username": in.Username}
	if err := s.signedInCall(r.Context(), "/v1/account/orders", body, &reply); err != nil {
		if onlineCode(err) == "product_changed" || onlineCode(err) == "account_changed" {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		requestError(w, err)
		return
	}
	jsonReply(w, reply)
}
