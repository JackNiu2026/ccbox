package workbench

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sylvinus/agent-vm/internal/license"
)

func TestTranslationWorkerPolicy(t *testing.T) {
	s := testServer(t)
	for _, path := range []string{"/", "/translation/tesseract.min.js", "/translation/worker.min.js", "/translation/translator-worker.js"} {
		w := request(s, "GET", path, "", "", true)
		csp := w.Header().Get("Content-Security-Policy")
		if strings.Contains(csp, "'wasm-unsafe-eval'") || strings.Contains(csp, "'unsafe-eval'") || !strings.Contains(csp, "script-src 'self'") {
			t.Errorf("unexpected script policy for %s: %s", path, csp)
		}
	}
}

func TestTranslationSessionPaths(t *testing.T) {
	const snapshot = "{\"active\":\"a\",\"tabs\":[{\"id\":\"a\",\"kind\":\"web\",\"document\":\"d\",\"url\":\"https://claude.ai/code/session_X?artifact=example\"}]}"
	match := func(s string) bool { return sameReplyTab([]byte(s), "a", "d", "/code/session_X") }
	if !match(snapshot) {
		t.Fatal("expected exact Code tab")
	}
	for _, invalid := range []string{
		strings.Replace(snapshot, "session_X", "session_Y", 1),
		strings.Replace(snapshot, "claude.ai", "claude.ai.example", 1),
		strings.Replace(snapshot, "\"id\"", "\"incognito\":true,\"id\"", 1),
		strings.Replace(snapshot, "\"tabs\"", "\"split\":{},\"tabs\"", 1),
	} {
		if match(invalid) {
			t.Fatal("accepted a mismatched tab")
		}
	}
	for path, valid := range map[string]bool{
		"/chat/abc-123": true, "/code/session_01X/": true, "/code/session_XX?artifact=x": false,
		"/code/settings": false, "/code/session_a/preview": false, "/chat/abc/../login": false,
	} {
		if replyPath.MatchString(path) != valid {
			t.Errorf("unexpected translation path decision for %q", path)
		}
	}
}

func TestTranslationRequiresUnlockedAccount(t *testing.T) {
	store, _, err := license.NewPaymentSandbox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	oldKey, oldHTTP := licensePublicKey, activationHTTP
	t.Cleanup(func() { licensePublicKey, activationHTTP = oldKey, oldHTTP })
	licensePublicKey = "test"
	activationHTTP = fakeAccountService(t, store)
	s := onlineTestServer(t)
	if err := s.createWithOnline("register", "translator", "password1", "", httptest.NewRequest("POST", "/api/account/create", nil)); err != nil {
		t.Fatal(err)
	}
	calls := 0
	activationHTTP = &http.Client{Transport: activationTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		var in map[string]string
		if r.URL.Path != "/v1/account/translate" || r.Header.Get("X-CCBox-Translation") != "deepseek" || r.Header.Get("Authorization") == "" || json.NewDecoder(r.Body).Decode(&in) != nil || len(in) != 3 || in["source"] != "zh" || in["text"] != "你好" || in["device"] == "" {
			t.Error("unexpected request")
		}
		w := httptest.NewRecorder()
		jsonReply(w, map[string]string{"text": "Hello"})
		return w.Result(), nil
	})}
	check := func(trusted bool, body string, status int) {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/account/translate", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if trusted {
			req.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: trustedViewProof(s.token)})
		}
		w := httptest.NewRecorder()
		s.translate(w, req)
		if w.Code != status || status == 200 && !strings.Contains(w.Body.String(), "Hello") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	const input = `{"source":"zh","text":"你好"}`
	check(false, input, 403)
	check(true, `{"source":"zh","text":"你好","url":"http://invalid/"}`, 400)
	check(true, input, 200)
	if calls != 1 {
		t.Fatal(calls)
	}

	s.ready = true
	const key = "12345678-1234-4abc-8def-123456789abc"
	s.browserControl = browserClientForTest(t, s, activationTransport(func(r *http.Request) (*http.Response, error) {
		var body struct{ Inline inlineSync }
		if r.URL.Path != "/claude-reply" || json.NewDecoder(r.Body).Decode(&body) != nil ||
			body.Inline.Mode != "both" || body.Inline.Updates[0].Text != "约 2 分钟" {
			t.Fatal("invalid inline relay")
		}
		response := httptest.NewRecorder()
		response.WriteString(`{"state":"inline","text":"","blocks":[{"key":"` + key + `","text":"about 2 min"}]}`)
		return response.Result(), nil
	}))
	valid := `{"id":"tab","path":"/code/session_ABC","document":"doc","inline":{"session":"` + key + `","mode":"both","updates":[{"key":"` + key + `","text":"约 2 分钟"}]}}`
	for _, input := range []string{valid, strings.Replace(valid, "both", "send", 1), strings.Replace(valid, `"document":"doc"`, `"document":""`, 1),
		strings.Replace(valid, "/code/session_ABC", "/login", 1), strings.Replace(valid, key, "bad", 1),
		strings.Replace(valid, `"id":"tab"`, `"desktop":"../bad"`, 1)} {
		req := httptest.NewRequest("POST", "/api/account/claude-reply", strings.NewReader(input))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: trustedViewProof(s.token)})
		w := httptest.NewRecorder()
		s.claudeReply(w, req)
		if input == valid && (w.Code != 200 || !strings.Contains(w.Body.String(), "about 2 min")) || input != valid && w.Code != 400 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	for _, tc := range []struct {
		tab    string
		status int
	}{
		{"", 200},
		{`,"document":""`, 200},
		{`,"document":"new"`, 410},
		{`,"login":true`, 410},
		{`,"blocked":true`, 410},
		{`,"incognito":true`, 410},
	} {
		s.browserControl = browserClientForTest(t, s, activationTransport(func(r *http.Request) (*http.Response, error) {
			if r.Method != "GET" || r.URL.Path != "/tabs" {
				t.Fatal("never request DOM access without a document")
			}
			response := httptest.NewRecorder()
			response.WriteString(`{"active":"tab","tabs":[{"id":"tab","kind":"web","url":"https://claude.ai/code/session_ABC?artifact=test"` + tc.tab + `}]}`)
			return response.Result(), nil
		}))
		req := httptest.NewRequest("POST", "/api/account/claude-reply", strings.NewReader(`{"id":"tab","path":"/code/session_ABC"}`))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: trustedViewProof(s.token)})
		w := httptest.NewRecorder()
		s.claudeReply(w, req)
		if w.Code != tc.status || tc.status == 200 && !strings.Contains(w.Body.String(), `"visual"`) {
			t.Fatalf("restored tab %q: status %d body %s", tc.tab, w.Code, w.Body.String())
		}
	}
	for _, tc := range []struct {
		guestStatus int
		body        string
		expected    int
	}{
		{400, `{"error":"Browser is starting"}`, 409},
		{400, `{"error":"Unknown browser action"}`, 501},
		{400, `{"error":"Browser target changed"}`, 410},
		{200, `{"state":"hidden","text":""}`, 200},
		{200, `{"message":"new","text":"` + strings.Repeat("a", 70000) + `"}`, 200},
	} {
		s.browserControl = browserClientForTest(t, s, activationTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path != "/claude-reply" {
				t.Fatal("unexpected guest route")
			}
			response := httptest.NewRecorder()
			response.WriteHeader(tc.guestStatus)
			response.WriteString(tc.body)
			return response.Result(), nil
		}))
		req := httptest.NewRequest("POST", "/api/account/claude-reply", strings.NewReader(`{"id":"tab","document":"d","path":"/chat/id"}`))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: trustedViewProof(s.token)})
		w := httptest.NewRecorder()
		s.claudeReply(w, req)
		var expected, actual map[string]string
		if w.Code != tc.expected || tc.expected == 200 && (json.Unmarshal([]byte(tc.body), &expected) != nil ||
			json.Unmarshal(w.Body.Bytes(), &actual) != nil || actual["text"] != expected["text"] ||
			actual["message"] != expected["message"] || actual["state"] != expected["state"]) {
			t.Fatalf("guest response %d: expected %d, got %d", tc.guestStatus, tc.expected, w.Code)
		}
	}
}
