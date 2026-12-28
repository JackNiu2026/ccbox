package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sylvinus/agent-vm/internal/host"
)

func securityLogin(t *testing.T, c *adminClient, user, pass string) *adminClient {
	t.Helper()
	login := c.do("POST", "api/login", testOrigin, map[string]string{"username": user, "password": pass})
	if login.Code != 200 {
		t.Fatalf("login failed for %s: %d", user, login.Code)
	}
	return &adminClient{t: t, mux: c.mux, cookie: login.Result().Cookies()[0]}
}

func TestAdminSecurityAccess(t *testing.T) {
	c, _, s := newTestAdmin(t)
	for _, p := range []string{"operators", "security"} {
		if w := c.do("GET", "api/"+p, "", nil); w.Code != 401 {
			t.Fatalf("anonymous %s: %d", p, w.Code)
		}
	}
	owner := securityLogin(t, c, "operator", goodLogin["password"])
	for _, role := range []string{"viewer", "support", "publisher", "operations"} {
		for _, p := range []string{"operators", "security", "security/revoke"} {
			if allowed(role, "POST", p) || allowed(role, "GET", p) {
				t.Fatalf("%s can manage %s", role, p)
			}
		}
	}
	r, err := s.authorize(httptest.NewRequest("GET", testOrigin+adminPrefix+"api/session", nil), owner.cookie.Value)
	if err != nil || actorRole(r) != "owner" || actor(r) != "operator" {
		t.Fatal("missing actor or role")
	}
}

func TestAdminSecurityOperators(t *testing.T) {
	c, store, s := newTestAdmin(t)
	owner := securityLogin(t, c, "operator", goodLogin["password"])
	const first = "testing-account-password"
	const second = "another-test-password"
	update := func(action, user, role, password string, want int) {
		t.Helper()
		w := owner.do("POST", "api/operators", testOrigin, map[string]string{"action": action, "user": user, "role": role, "password": password})
		if w.Code != want {
			t.Fatalf("%s %s = %d, want %d: %s", action, user, w.Code, want, w.Body)
		}
	}
	update("create", "OPERATOR", "support", first, 400)
	update("disable", "operator", "", "", 400)
	update("create", "alice", "owner", first, 400)
	update("create", "alice", "support", "short", 400)
	update("create", "alice", "support", first, 200)
	update("create", "ALICE", "viewer", first, 400)
	op := securityLogin(t, c, "alice", first)
	if op.do("GET", "api/operators", "", nil).Code != 403 || op.do("POST", "api/security", testOrigin, map[string]int{}).Code != 403 {
		t.Fatal("operator gained admin access")
	}
	revoked := func() {
		t.Helper()
		if w := op.do("GET", "api/session", "", nil); decode[map[string]any](t, w)["authenticated"] != false {
			t.Fatal("session survived mutation")
		}
	}
	update("role", "alice", "owner", "", 400)
	update("role", "alice", "viewer", "", 200)
	revoked()
	op = securityLogin(t, c, "alice", first)
	if got := op.do("GET", "api/overview", "", nil); got.Code != 403 {
		t.Fatal("stale role")
	}
	update("reset", "alice", "", second, 200)
	revoked()
	deny := func(pass string) {
		t.Helper()
		if w := c.do("POST", "api/login", testOrigin, map[string]string{"username": "alice", "password": pass}); w.Code != 401 {
			t.Fatal("invalid credentials accepted")
		}
	}
	deny(first)
	op = securityLogin(t, c, "alice", second)
	update("disable", "alice", "", "", 200)
	revoked()
	deny(second)
	update("enable", "alice", "", "", 200)
	file := filepath.Join(s.audit.dir, "admin-security.json")
	if err := host.CheckPrivateFile(file); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(file)
	if err != nil || strings.Contains(string(raw), first) || strings.Contains(string(raw), second) {
		t.Fatal("insecure password file")
	}
	for _, p := range []string{"operators", "security", "audit"} {
		w := owner.do("GET", "api/"+p, "", nil)
		result := w.Body.String()
		if w.Code != 200 || !strings.Contains(result, "alice") || strings.Contains(result, first) || strings.Contains(result, second) || strings.Contains(result, "argon2id") || strings.Contains(result, "salt") || strings.Contains(result, owner.cookie.Value) {
			t.Fatalf("bad or unsafe %s response", p)
		}
		if p == "audit" && !strings.Contains(result, "operators.reset") {
			t.Fatal("reset not audited")
		}
	}
	restarted := newAdminServer(store, s.audit.dir, "operator", goodLogin["password"], nil)
	mux := http.NewServeMux()
	restarted.register(mux)
	op = securityLogin(t, &adminClient{t: t, mux: mux}, "alice", second)
	if got := decode[map[string]any](t, op.do("GET", "api/session", "", nil)); got["role"] != "viewer" {
		t.Fatal("role not persisted")
	}
}

func TestAdminSecurityFileOperator(t *testing.T) {
	c, _, s := newTestAdmin(t)
	dir := t.TempDir()
	secret := filepath.Join(dir, "secret")
	config := filepath.Join(dir, "operators.json")
	body, _ := json.Marshal([]map[string]string{{"user": "legacy", "role": "viewer", "password_file": secret}})
	if err := host.CreatePrivateFile(secret, []byte("legacy-password")); err != nil {
		t.Fatal(err)
	}
	if err := host.CreatePrivateFile(config, body); err != nil {
		t.Fatal(err)
	}
	if err := s.loadOperators(config); err != nil {
		t.Fatal(err)
	}
	owner := securityLogin(t, c, "operator", goodLogin["password"])
	if w := owner.do("GET", "api/operators", "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "legacy") {
		t.Fatal("file operator missing")
	}
	for _, action := range []string{"create", "reset", "disable", "role"} {
		if w := owner.do("POST", "api/operators", testOrigin, map[string]string{"action": action, "user": "legacy", "role": "support", "password": "changed-secret"}); w.Code != 400 {
			t.Fatalf("file operator %s = %d", action, w.Code)
		}
	}
	securityLogin(t, c, "legacy", "legacy-password")
	// A busy operator should not be able to evict the last owner session.
	now := time.Now()
	s.now = func() time.Time { return now }
	for range maxSessions {
		now = now.Add(time.Second)
		securityLogin(t, c, "legacy", "legacy-password")
	}
	if len(s.sessions) > maxSessions || owner.do("GET", "api/operators", "", nil).Code != 200 {
		t.Fatal("operator session churn evicted the owner")
	}
}

func TestAdminSecuritySessions(t *testing.T) {
	c, _, s := newTestAdmin(t)
	now := time.Now()
	s.now = func() time.Time { return now }
	owner := securityLogin(t, c, "operator", goodLogin["password"])
	other := securityLogin(t, c, "operator", goodLogin["password"])
	w := owner.do("GET", "api/security", "", nil)
	if w.Code != 200 || strings.Contains(w.Body.String(), other.cookie.Value) {
		t.Fatalf("bad session list: %d", w.Code)
	}
	data := decode[struct {
		Sessions []struct {
			ID      string
			Current bool
		}
	}](t, w)
	if len(data.Sessions) != 2 {
		t.Fatal("need two sessions")
	}
	for _, row := range data.Sessions {
		status := 200
		if row.Current {
			status = 400
		}
		if got := owner.do("POST", "api/security/revoke", testOrigin, map[string]string{"id": row.ID}); got.Code != status {
			t.Fatalf("revoke %d expected %d", got.Code, status)
		}
	}
	if other.do("GET", "api/security", "", nil).Code != 401 {
		t.Fatal("revoked session still authorized")
	}
	save := func(minutes, limit, status int) {
		t.Helper()
		got := owner.do("POST", "api/security", testOrigin, map[string]int{"idle_minutes": minutes, "max_failures": limit})
		if got.Code != status {
			t.Fatalf("save policy %d want %d", got.Code, status)
		}
	}
	save(-1, 8, 400)
	save(1, 8, 400)
	save(241, 8, 400)
	save(0, 8, 200)
	save(20, 1, 400)
	save(20, 3, 200)
	if w := owner.do("GET", "api/session", "", nil); w.Result().Cookies()[0].MaxAge != 1200 || decode[map[string]any](t, w)["idle"] != float64(1200) {
		t.Fatal("cookie timeout unchanged")
	}
	for range 3 {
		c.do("POST", "api/login", testOrigin, map[string]string{"username": "invalid", "password": "incorrect"})
	}
	if blocked := c.do("POST", "api/login", testOrigin, goodLogin); blocked.Code != 429 || blocked.Header().Get("Retry-After") != "900" {
		t.Fatal("failure threshold ignored")
	}
	if got := owner.do("GET", "api/security", "", nil); !strings.Contains(got.Body.String(), "login.blocked") || strings.Contains(got.Body.String(), "incorrect") {
		t.Fatal("missing or unsafe login alert")
	}
	now = now.Add(20 * time.Minute)
	if owner.do("GET", "api/security", "", nil).Code != 401 {
		t.Fatal("idle session still active")
	}
	securityLogin(t, c, "operator", goodLogin["password"])
}

func TestAdminBrowserSession(t *testing.T) {
	c, _, s := newTestAdmin(t)
	start := time.Now()
	now := start
	s.now = func() time.Time { return now }
	owner := securityLogin(t, c, "operator", goodLogin["password"])
	if owner.cookie.MaxAge != 0 || !owner.cookie.Expires.IsZero() || !owner.cookie.HttpOnly {
		t.Fatal("expected session-only login cookie")
	}
	for _, d := range []time.Duration{45 * time.Minute, 12 * time.Hour, 3 * 24 * time.Hour, browserSessionLimit - time.Second} {
		now = start.Add(d)
		w := owner.do("GET", "api/session", "", nil)
		info := decode[map[string]any](t, w)
		if info["authenticated"] != true || info["idle"] != float64(0) || info["expires"] != float64(start.Add(browserSessionLimit).Unix()) {
			t.Fatalf("unexpected session at %v: %v", d, info)
		}
		if w := owner.do("GET", "api/security", "", nil); w.Code != 200 {
			t.Fatalf("session pruned at %v", d)
		}
	}
	now = start.Add(browserSessionLimit)
	if decode[map[string]any](t, owner.do("GET", "api/session", "", nil))["authenticated"] != false || owner.do("GET", "api/overview", "", nil).Code != 401 {
		t.Fatal("absolute expiry not enforced")
	}
}

func TestAdminIdleToggle(t *testing.T) {
	c, _, s := newTestAdmin(t)
	now := time.Now()
	s.now = func() time.Time { return now }
	owner := securityLogin(t, c, "operator", goodLogin["password"])
	for _, bad := range []map[string]any{{"max_failures": 8}, {"max_failures": 8, "idle_minutes": nil}} {
		if owner.do("POST", "api/security", testOrigin, bad).Code != 400 {
			t.Fatal("missing idle value disabled timeout")
		}
	}
	for _, minutes := range []int{45, 0} {
		w := owner.do("POST", "api/security", testOrigin, map[string]int{"idle_minutes": minutes, "max_failures": 8})
		if cookies := w.Result().Cookies(); w.Code != 200 || len(cookies) != 1 || cookies[0].MaxAge != minutes*60 {
			t.Fatalf("cookie not updated with policy: %d minutes", minutes)
		}
	}
	now = now.Add(2 * time.Hour)
	if owner.do("GET", "api/overview", "", nil).Code != 200 {
		t.Fatal("old 45-minute limit still applied")
	}
}

func TestAdminSecurityPolicyDoesNotReviveSessions(t *testing.T) {
	c, _, s := newTestAdmin(t)
	now := time.Now()
	s.now = func() time.Time { return now }
	s.security.IdleMinutes = 45
	// Switching off idle expiry must not bring back a stale session.
	stale := securityLogin(t, c, "operator", goodLogin["password"])
	now = now.Add(10 * time.Minute)
	owner := securityLogin(t, c, "operator", goodLogin["password"])
	now = now.Add(35 * time.Minute)
	w := owner.do("POST", "api/security", testOrigin, map[string]int{"idle_minutes": 0, "max_failures": 8})
	if w.Code != 200 {
		t.Fatalf("save policy: %d", w.Code)
	}
	if stale.do("GET", "api/security", "", nil).Code != 401 {
		t.Fatal("a longer idle limit revived an expired session")
	}
}

func TestAdminSecurityUnicodeNameRestart(t *testing.T) {
	c, store, s := newTestAdmin(t)
	owner := securityLogin(t, c, "operator", goodLogin["password"])
	const pass = "unicode-operator"
	for _, name := range []string{"i", "İ", "I"} {
		want := 400
		if name == "i" {
			want = 200
		}
		w := owner.do("POST", "api/operators", testOrigin, map[string]string{"action": "create", "user": name, "role": "viewer", "password": pass})
		if w.Code != want {
			t.Errorf("create %q: got %d want %d", name, w.Code, want)
		}
	}
	restarted := newAdminServer(store, s.audit.dir, "operator", goodLogin["password"], nil)
	mux := http.NewServeMux()
	restarted.register(mux)
	securityLogin(t, &adminClient{t: t, mux: mux}, "i", pass)
}

func TestAdminSecurityRecovery(t *testing.T) {
	c, store, s := newTestAdmin(t)
	owner := securityLogin(t, c, "operator", goodLogin["password"])
	policy := map[string]int{"idle_minutes": 60, "max_failures": 6}
	if w := owner.do("POST", "api/security", testOrigin, policy); w.Code != 200 {
		t.Fatal("could not save policy")
	}
	reload := func() *adminClient {
		next := newAdminServer(store, s.audit.dir, "operator", goodLogin["password"], nil)
		mux := http.NewServeMux()
		next.register(mux)
		return securityLogin(t, &adminClient{t: t, mux: mux}, "operator", goodLogin["password"])
	}
	owner = reload()
	if owner.cookie.MaxAge != 3600 {
		t.Fatal("saved policy did not survive restart")
	}
	policy["idle_minutes"] = 0
	if w := owner.do("POST", "api/security", testOrigin, policy); w.Code != 200 {
		t.Fatal("could not disable idle expiry")
	}
	owner = reload()
	if owner.cookie.MaxAge != 0 {
		t.Fatal("disabled idle timeout did not survive restart")
	}
	const corrupt = "{"
	if err := os.WriteFile(s.securityFile(), []byte(corrupt), 0600); err != nil {
		t.Fatal(err)
	}
	owner = reload()
	if owner.cookie.MaxAge != 45*60 || owner.do("POST", "api/security", testOrigin, policy).Code != 503 || owner.do("GET", "api/operators", "", nil).Code != 503 {
		t.Fatal("invalid security configuration not isolated")
	}
	if raw, err := os.ReadFile(s.securityFile()); err != nil || string(raw) != corrupt {
		t.Fatal("invalid config overwritten")
	}
}

func TestAdminSecuritySaveFailure(t *testing.T) {
	c, _, s := newTestAdmin(t)
	owner := securityLogin(t, c, "operator", goodLogin["password"])
	if err := os.Mkdir(s.securityFile(), 0700); err != nil {
		t.Fatal(err)
	}
	got := owner.do("POST", "api/operators", testOrigin, map[string]string{"action": "create", "user": "unsaved", "role": "viewer", "password": "transient-secret"})
	if got.Code != 503 || strings.Contains(owner.do("GET", "api/operators", "", nil).Body.String(), "unsaved") {
		t.Fatal("unsaved operator visible")
	}
	if got = owner.do("POST", "api/security", testOrigin, map[string]int{"idle_minutes": 60, "max_failures": 6}); got.Code != 503 || owner.do("GET", "api/session", "", nil).Result().Cookies()[0].MaxAge != 0 {
		t.Fatal("unsaved policy applied")
	}
}
