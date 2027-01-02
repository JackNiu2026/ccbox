package workbench

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func aiRequest(s *Server, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, s.origin+path, strings.NewReader(body))
	r.Header.Set("Origin", s.origin)
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: s.cookieName(), Value: s.session})
	r.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: trustedViewProof(s.token)})
	w := httptest.NewRecorder()
	s.handler().ServeHTTP(w, r)
	return w
}

func TestAIGrokIndependentProfiles(t *testing.T) {
	s := testServer(t)
	const root = "/api/ai-profiles"
	ids := map[string]bool{}
	for i, provider := range []string{"codex", "antigravity", "grok"} {
		request := fmt.Sprintf(`{"provider":%q,"revision":%d,"label":"Work","requestId":"add-profile-%d"}`, provider, i, i)
		w := aiRequest(s, "POST", root, request)
		var idx aiIndex
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &idx) != nil || !idx.valid() || len(idx.Profiles) != i+1 {
			t.Fatal(w.Code, w.Body)
		}
		p := idx.Profiles[i]
		if p.Provider != provider || ids[p.ID] || p.Confirmed {
			t.Fatal(p)
		}
		ids[p.ID] = true
	}
}

func TestAIProfilePersistenceAndClaudeCompatibility(t *testing.T) {
	s := testServer(t)
	old := filepath.Join(s.profile, "claude-accounts.json")
	if err := os.WriteFile(old, []byte("[]\n"), 0600); err != nil {
		t.Fatal(err)
	}
	const root = "/api/ai-profiles"
	for i := 0; i < 2; i++ {
		if w := aiRequest(s, "GET", root, ""); w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Code, w.Body)
		}
	}
	if _, err := os.Lstat(filepath.Join(s.profile, aiProfileFile)); !os.IsNotExist(err) {
		t.Fatal("side effect on GET")
	}
	post := func(path, body string, want int) aiIndex {
		t.Helper()
		w := aiRequest(s, "POST", path, body)
		if w.Code != want {
			t.Fatal(w.Code, w.Body, body)
		}
		var idx aiIndex
		if want == 200 && (json.Unmarshal(w.Body.Bytes(), &idx) != nil || !idx.valid()) {
			t.Fatal(w.Body)
		}
		return idx
	}
	const add = `{"provider":"codex","revision":0,"label":"工作","requestId":"example-1"}`
	idx := post(root, add, 200)
	id := idx.Profiles[0].ID
	if idx.Revision != 1 || len(idx.Defaults) != 0 || idx.Profiles[0].Confirmed {
		t.Fatal(idx)
	}
	if replay := post(root, add, 200); replay.Profiles[0].ID != id {
		t.Fatal("duplicated request")
	}
	post(root, strings.Replace(add, "工作", "变更", 1), 409)
	post(root, strings.Replace(add, "example-1", "example-2", 1), 409)
	post(root, `{"provider":"antigravity","revision":1,"label":"工作","requestId":"example-3"}`, 200)
	path := root + "/" + id + "/actions"
	for i, action := range []string{"set-default", "archive", "restore"} {
		next := post(path, fmt.Sprintf(`{"action":%q,"requestId":"change-%d","revision":%d}`, action, i, i+2), 200)
		if (next.Defaults["codex"] == id) != (i == 0) || next.Profiles[0].Archived != (i == 1) {
			t.Fatal(next)
		}
	}
	post(path, `{"action":"confirm","requestId":"confirm-1","revision":5}`, 409)
	post(path, `{"action":"rename","label":"个人","requestId":"rename-1","revision":5}`, 200)
	restored, err := loadAIIndex(s.profile)
	if err != nil || restored.Profiles[0].Label != "个人" || restored.Revision != 6 {
		t.Fatal(restored, err)
	}
	if b, err := os.ReadFile(old); err != nil || string(b) != "[]\n" {
		t.Fatal("Claude data modified")
	}
}

func TestAIProfileRejectsMalformedOrPrivateFields(t *testing.T) {
	s := testServer(t)
	const root = "/api/ai-profiles"
	for _, body := range []string{
		`{"provider":"claude","revision":0,"label":"工作","requestId":"example-3"}`,
		`{"provider":"codex","revision":0,"label":"line\nbreak","requestId":"example-3"}`,
		`{"provider":"codex","revision":0,"label":"x","requestId":"example-3","home":"x"}`,
		`{"provider":"codex","revision":0,"label":"x","requestId":"example-3","token":"bad"}`,
		`{"provider":"codex","label":"x","requestId":"example-3"}`,
	} {
		if w := aiRequest(s, "POST", root, body); w.Code < 400 {
			t.Fatal(body)
		}
	}
	path := filepath.Join(s.profile, aiProfileFile)
	for _, bad := range []string{"null", "{}", "{", `{"version":1,"profiles":[],"defaultByProvider":{"codex":"invalid"}}`, `{"version":1,"profiles":[],"defaultByProvider":{},"token":"private"}`} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if w := aiRequest(s, "GET", root, ""); w.Code != 409 || strings.Contains(w.Body.String(), "private") {
			t.Fatal(w.Code, w.Body)
		}
		if w := aiRequest(s, "POST", root, `{"provider":"codex","revision":0,"label":"x","requestId":"example-3"}`); w.Code != 409 {
			t.Fatal(w.Code, w.Body)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != bad {
			t.Fatal("corrupt data overwritten")
		}
	}
}

func TestAIClientAccessBoundary(t *testing.T) {
	s := testServer(t)
	for _, path := range []string{"/api/ai-clients", "/api/ai-profiles", "/api/ai-sessions/abc/vnc", "/api/ai-sessions/abc/vnc-credentials"} {
		if w := request(s, "GET", path, "", "", true); w.Code != 404 {
			t.Error(path, w.Code)
		}
	}
	if w := aiRequest(s, "POST", "/api/ai-clients/other/open", "{}"); w.Code != 404 {
		t.Fatal(w.Code)
	}
	s.remote = newRemoteGateway(s.profile)
	defer s.remote.close()
	s.remote.setRemote(true)
	for _, path := range []string{"/api/ai-browser-users", "/api/ai-profiles", "/api/ai-clients/codex/open", "/api/ai-clients/antigravity/maintenance", "/api/ai-sessions/abc/input"} {
		if w := aiRequest(s, "POST", path, "{}"); w.Code != 404 {
			t.Error(path, w.Code)
		}
	}
	s.remote.setRemote(false)
	s.account.lock()
	if w := aiRequest(s, "GET", "/api/ai-profiles", ""); w.Code != 423 {
		t.Fatal(w.Code)
	}
}
