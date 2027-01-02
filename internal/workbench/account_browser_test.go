package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/managedproxy"
)

func TestAccountBrowserRequiresExplicitExistingManagedIdentity(t *testing.T) {
	s := testServer(t)
	id := strings.Repeat("a", 24)
	for _, input := range []terminalRequest{
		{Kind: "shell", ClaudeAccountID: id}, {Kind: "claude-login"}, {Kind: "claude", ClaudeAccountID: id}, {Kind: "claude-login", ClaudeAccountID: id, sharedID: "abc"},
	} {
		input.AccountBrowser = true
		if _, err := s.createTerminal(input); !errors.Is(err, errAccountBrowserIdentity) {
			t.Fatal(err)
		}
	}
	if _, err := s.loadClaudeAccounts(); err != nil {
		t.Fatal(err)
	}
}

func TestAccountBrowserPinsRouteAndRetiresFlow(t *testing.T) {
	s, gate := grantedToolUpdateServer(t)
	id, profile := strings.Repeat("a", 24), strings.Repeat("b", 24)
	selection := claudeSelection{ID: id, GuestID: profile}
	register := func(email string) {
		t.Helper()
		if err := s.saveClaudeAccounts(claudeAccountList{Accounts: []claudeAccount{{ID: id, Source: "managed", ProfileID: profile, Email: email}}}); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	register("")
	if _, _, err := s.reserveAccountBrowser(ctx, selection); !errors.Is(err, errAccountBrowserIdentity) {
		t.Fatal(err)
	}
	register("example@example.org")
	if _, _, err := s.reserveAccountBrowser(ctx, claudeSelection{ID: id, GuestID: id}); !errors.Is(err, errAccountBrowserIdentity) {
		t.Fatal(err)
	}
	manifest := s.guestManifest
	s.guestManifest = nil
	if _, _, err := s.reserveAccountBrowser(ctx, selection); !errors.Is(err, errGuestUpdateRequired) {
		t.Fatal(err)
	}
	s.guestManifest = manifest
	s.networkPaused = true
	if _, _, err := s.reserveAccountBrowser(ctx, selection); !errors.Is(err, errAccountBrowserRoute) {
		t.Fatal(err)
	}
	s.networkPaused = false
	calls := make(chan string, 4)
	guest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Login, Profile, URL string
			Number              int
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil || len(in.Login) != 32 || in.URL != "" {
			t.Error("bad browser request")
		}
		if r.URL.Path == "/login-profile" && (in.Profile != profile || in.Number != 1) {
			t.Error("wrong profile")
		}
		calls <- r.URL.Path + in.Login
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer guest.Close()
	s.browserControl = localBrowserClient(t, s.lifetimeContext(), guest)
	defer s.browserControl.close()
	flow, finish, err := s.reserveAccountBrowser(ctx, selection)
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || <-calls != "/login-profile"+flow {
		t.Fatal("not reserved")
	}
	if err := s.applyProxy(managedproxy.Store{}, cage.Config{}, nil, false); !errors.Is(err, errAccountBrowserBusy) {
		t.Fatal(err)
	}
	session := newTerminalSession(nil)
	session.id = "1234567890abcdef"
	session.loginGuestID = flow
	s.terminals.sessions = map[string]*terminalSession{session.id: session}
	gate.Close("revoked")
	w := request(s, "POST", "/api/terminals/"+session.id+"/login-link", s.origin, `{"url":"https://claude.ai/oauth/authorize?state=private"}`, true)
	if w.Code != 409 {
		t.Fatal(w.Code)
	}
	finish()
	finish()
	if len(calls) != 1 || <-calls != "/login-finish"+flow || s.accountBrowserCount != 0 {
		t.Fatal("login leaked or cleanup not scoped")
	}
	if _, _, err := s.reserveAccountBrowser(ctx, selection); !errors.Is(err, errAccountBrowserRoute) {
		t.Fatal(err)
	}
}

func TestAccountBrowserLockEndsGuestSignIn(t *testing.T) {
	s, _ := grantedToolUpdateServer(t)
	id := strings.Repeat("b", 24)
	if err := s.saveClaudeAccounts(claudeAccountList{Accounts: []claudeAccount{{ID: id, Source: "managed", Email: "saved@example.org"}}}); err != nil {
		t.Fatal(err)
	}
	closed := make(chan struct{}, 2)
	guest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login-finish" {
			closed <- struct{}{}
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer guest.Close()
	s.browserControl = localBrowserClient(t, s.lifetimeContext(), guest)
	defer s.browserControl.close()
	_, finish, err := s.reserveAccountBrowser(context.Background(), claudeSelection{ID: id, GuestID: id})
	if err != nil {
		t.Fatal(err)
	}
	defer finish()
	s.account.lock()
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("login retained after local lock")
	}
}
func TestAccountBrowserRuntimeUsesLiveProof(t *testing.T) {
	s, _ := grantedToolUpdateServer(t)
	id := strings.Repeat("b", 24)
	if err := s.saveClaudeAccounts(claudeAccountList{Accounts: []claudeAccount{{ID: id, Source: "managed", Email: "saved@example.org"}}}); err != nil {
		t.Fatal(err)
	}
	s.credentials.Token = "fixture-token"
	s.guestManifest = &cage.GuestManifest{Protocol: 1, AppVersion: "1.4.1", Revision: "93bace504515850077064504ff504fafed51900583effb3e3830ac7d7d3507ae"}
	selection := claudeSelection{ID: id, GuestID: id}
	for _, proof := range []string{"", "wrong", cage.RequiredGuestManifest().Revision} {
		guest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/health" {
				_ = json.NewEncoder(w).Encode(map[string]any{"ready": true, "browserRuntime": proof})
				return
			}
			if proof != cage.RequiredGuestManifest().Revision {
				t.Error("login attempted with stale controller")
			}
			_, _ = w.Write([]byte(`{"ok":true}`))
		}))
		s.browserControl = localBrowserClient(t, s.lifetimeContext(), guest)
		_, done, err := s.reserveAccountBrowser(context.Background(), selection)
		if done != nil {
			done()
		}
		s.browserControl.close()
		guest.Close()
		if proof == cage.RequiredGuestManifest().Revision {
			if err != nil {
				t.Fatal(err)
			}
		} else if !errors.Is(err, errGuestUpdateRequired) {
			t.Fatal(err)
		}
	}
}
