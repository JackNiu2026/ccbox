package workbench

import (
	"context"
	"net/http"
	"os"
	"time"
)

func (s *Server) ownsAIProfile(c aiClient) bool {
	if c.Session == nil || c.Pending || c.Unavailable || c.External || !c.Installed {
		return false
	}
	idx, err := loadAIIndex(s.profile)
	p := idx.find(c.Session.ProfileID)
	return err == nil && p != nil && !p.Archived && p.Provider == c.Provider
}

// One pending browser transaction per guest. Every renewal is bound to the
// captured unlock generation. The guest refuses stale leases even when SSH
// disappears before we can explicitly cancel the transaction.
type aiLogin struct {
	session   aiSession
	provider  string
	token     string
	requestID string
	cancel    context.CancelFunc
	done      chan struct{}
}

func (s *Server) revokeAILogin() {
	s.aiClients.mu.Lock()
	defer s.aiClients.mu.Unlock()
	s.aiClients.loginGeneration++
	if l := s.aiClients.login; l != nil {
		l.cancel()
	}
}

func (s *Server) endAILogin(sid string) {
	s.aiClients.mu.Lock()
	l := s.aiClients.login
	if l != nil && l.session.ID == sid {
		l.cancel()
	}
	s.aiClients.mu.Unlock()
}

func (l *aiLogin) script(action string) string {
	prefix := aiGuard(l.provider, l.session) + "cd " + aiRuntime(l.session.ID) + " || exit 1\n"
	if action == "begin" {
		return prefix + "umask 077; printf '%s\\n' " + l.token + " > login.next && mv -f login.next login"
	}
	prefix += "test \"$(cat login)\" = " + l.token + " || exit 1\n"
	if action == "cancel" {
		return prefix + "unlink login"
	}
	return prefix + "touch -c login"
}

func (s *Server) trackAIViewer(sid string) func() {
	state := &s.aiClients
	state.mu.Lock()
	if state.viewers == nil {
		state.viewers = make(map[string]int)
	}
	state.viewers[sid]++
	state.mu.Unlock()
	return func() {
		state.mu.Lock()
		defer state.mu.Unlock()
		state.viewers[sid]--
		if state.viewers[sid] == 0 {
			delete(state.viewers, sid)
			if l := state.login; l != nil && l.session.ID == sid {
				l.cancel()
			}
		}
	}
}

func (s *Server) aiLoginAction(w http.ResponseWriter, r *http.Request, sid, action, requestID string) {
	if !aiRequestID.MatchString(requestID) {
		http.Error(w, "请求编号无效", 400)
		return
	}
	if action == "cancel-login" {
		s.aiClients.mu.Lock()
		l := s.aiClients.login
		s.aiClients.mu.Unlock()
		if l != nil && l.session.ID == sid && l.requestID == requestID {
			l.cancel()
			select {
			case <-l.done:
			case <-r.Context().Done():
				return
			}
		}
		jsonReply(w, map[string]any{"ok": true, "expiresIn": 0})
		return
	}
	s.aiClients.mu.Lock()
	generation := s.aiClients.loginGeneration
	s.aiClients.mu.Unlock()
	epoch, ok := r.Context().Value(aiEpochKey{}).(context.Context)
	if !ok || epoch.Err() != nil || os.Getenv("CCBOX_DISABLE_AI_CLIENTS") == "1" || s.trialBlocked("/api/ai-profiles", "POST") || !s.phoneSurfaceNetwork(r.Context()) {
		http.Error(w, "请先解锁并通过网络安全检查", 403)
		return
	}

	c, err := s.findAISession(r.Context(), sid)
	if err != nil || !s.ownsAIProfile(c) {
		http.Error(w, errAIConflict.Error(), 409)
		return
	}
	lock := s.aiClients.displayLock(c.Provider)
	if !lock.TryRLock() {
		http.Error(w, errAIConflict.Error(), 409)
		return
	}
	defer lock.RUnlock()
	life, finish, err := s.beginActivity(epoch)
	if err != nil {
		http.Error(w, errAIConflict.Error(), 409)
		return
	}
	ctx, cancel := context.WithTimeout(life, 5*time.Minute)
	l := &aiLogin{session: *c.Session, provider: c.Provider, token: randomToken()[:24], requestID: requestID, cancel: cancel, done: make(chan struct{})}
	s.aiClients.mu.Lock()
	if generation != s.aiClients.loginGeneration || s.aiClients.login != nil || s.aiClients.viewers[sid] == 0 {
		s.aiClients.mu.Unlock()
		cancel()
		finish()
		http.Error(w, "请连接当前画面并结束其他登录授权后重试", 409)
		return
	}
	s.aiClients.login = l
	s.aiClients.mu.Unlock()
	init, stop := context.WithTimeout(ctx, 6*time.Second)
	_, err = s.guest(init, l.script("begin"))
	stop()
	if err != nil || r.Context().Err() != nil {
		cancel()
	}
	go func() {
		defer finish()
		defer cancel()
		defer close(l.done)
		defer func() {
			cleanup, end := context.WithTimeout(context.Background(), 3*time.Second)
			defer end()
			_, _ = s.guest(cleanup, l.script("cancel"))
			s.aiClients.mu.Lock()
			if s.aiClients.login == l {
				s.aiClients.login = nil
			}
			s.aiClients.mu.Unlock()
		}()
		tick := time.NewTicker(3 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if !s.refreshAILogin(ctx, l) {
					return
				}
			}
		}
	}()
	if err != nil || ctx.Err() != nil {
		http.Error(w, "授权窗口未能开启", 409)
		return
	}
	jsonReply(w, map[string]any{"ok": true, "expiresIn": 300})
}

func (s *Server) refreshAILogin(ctx context.Context, l *aiLogin) bool {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	if s.trialBlocked("/api/ai-clients/"+l.provider+"/open", "POST") || !s.phoneSurfaceNetwork(ctx) {
		return false
	}
	_, err := s.guestQuick(ctx, l.script("renew"))
	return err == nil
}
