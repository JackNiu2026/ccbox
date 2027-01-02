package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/sylvinus/agent-vm/internal/cage"
)

var (
	errAccountBrowserIdentity = errors.New("独立账号浏览器仅支持已确认身份的 Linux 客机独立账号")
	errAccountBrowserRoute    = errors.New("账号授权需要已通过检查的当前内置代理线路")
	errAccountBrowserBusy     = errors.New("请先结束独立账号浏览器的登录终端，再切换线路或登录方式")
)

// Use the same live gate as the guest CLI. A cached report may still look
// valid when the host has already withdrawn its grant.
func (s *Server) accountBrowserRoute(ctx context.Context) bool {
	cfg, err := loadConfig(s.configPath)
	return err == nil && cfg.RequireManagedProxy(s.profile) == nil && s.phoneSurfaceNetwork(ctx)
}

// Only the live authenticated browser can attest its temporary runtime.
func (s *Server) liveBrowserRuntime(ctx context.Context, manifest *cage.GuestManifest, token string) bool {
	if manifest == nil || !manifest.SupportsBrowserRuntime() || token == "" || s.macosGuest != nil || s.windowsGuest != nil {
		return false
	}
	var health struct {
		Ready    bool   `json:"ready"`
		Revision string `json:"browserRuntime"`
	}
	b, err := s.guestAPI(ctx, token, "GET", "/health", nil)
	return err == nil && json.Unmarshal(b, &health) == nil && health.Ready && health.Revision == cage.RequiredGuestManifest().Revision
}

// Caller owns s.op until the terminal has been published or the reservation
// released. A delayed finish must never dispose a subsequent login.
func (s *Server) reserveAccountBrowser(ctx context.Context, selection claudeSelection) (string, func(), error) {
	epoch, unlocked := s.account.access()
	if !unlocked {
		return "", nil, errClaudeAccessLost
	}
	s.claudeAccounts.mu.Lock()
	list, err := s.loadClaudeAccounts()
	s.claudeAccounts.mu.Unlock()
	if err != nil {
		return "", nil, err
	}
	number := 0
	for i, a := range list.Accounts {
		if a.ID == selection.ID && a.Source == "managed" && validClaudeID(selection.GuestID) && a.guestID() == selection.GuestID && strings.TrimSpace(a.Email) != "" && a.Status != "duplicate" {
			number = i + 1
			break
		}
	}
	if number == 0 {
		return "", nil, errAccountBrowserIdentity
	}
	s.mu.Lock()
	manifest := s.guestManifest
	token := s.credentials.Token
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if manifest == nil || (!manifest.Current() && !s.liveBrowserRuntime(ctx, manifest, token)) {
		return "", nil, errGuestUpdateRequired
	}
	if !s.accountBrowserRoute(ctx) {
		return "", nil, errAccountBrowserRoute
	}
	flow := randomToken()[:32]
	s.mu.Lock()
	s.accountBrowserCount++
	s.mu.Unlock()
	done := make(chan struct{})
	finish := sync.OnceFunc(func() {
		close(done)
		cleanup, stop := context.WithTimeout(s.lifetimeContext(), 8*time.Second)
		defer stop()
		body, _ := json.Marshal(map[string]string{"login": flow})
		_, _ = s.guestAPI(cleanup, token, "POST", "/login-finish", body)
		s.mu.Lock()
		s.accountBrowserCount--
		s.mu.Unlock()
	})
	body, _ := json.Marshal(map[string]any{"login": flow, "profile": selection.GuestID, "number": number})
	data, err := s.guestAPI(ctx, token, "POST", "/login-profile", body)
	var response struct {
		OK bool `json:"ok"`
	}
	if err != nil || json.Unmarshal(data, &response) != nil || !response.OK {
		finish()
		return "", nil, errors.New("独立账号浏览器未就绪，请检查环境组件或关闭旧登录窗口")
	}
	if epoch.Err() != nil {
		finish()
		return "", nil, errClaudeAccessLost
	}
	if !s.accountBrowserRoute(ctx) {
		finish()
		return "", nil, errAccountBrowserRoute
	}
	go func() {
		lifetime, stop := context.WithTimeout(s.lifetimeContext(), 15*time.Minute)
		defer stop()
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-epoch.Done():
				finish()
				return
			case <-lifetime.Done():
				finish()
				return
			case <-ticker.C:
				probe, cancel := context.WithTimeout(lifetime, 2*time.Second)
				allowed := s.accountBrowserRoute(probe)
				cancel()
				if !allowed {
					finish()
					return
				}
			}
		}
	}()
	return flow, finish, nil
}
