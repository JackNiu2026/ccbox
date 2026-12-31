package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/sylvinus/agent-vm/internal/license"
)

func TestTranslationLocalChatModel(t *testing.T) {
	for _, u := range []string{"", "https://external.example", "http://127.0.0.1:5500/api"} {
		if configuredTranslator("http://127.0.0.1:5500", u, "local-model") != nil {
			t.Fatal("misconfigured model must fail closed")
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model    string
			Messages []struct{ Role, Content string }
		}
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "" ||
			json.NewDecoder(r.Body).Decode(&request) != nil || request.Model != "local-model" ||
			len(request.Messages) != 2 || request.Messages[1].Role != "user" {
			t.Error("unexpected model request")
			return
		}
		if request.Messages[1].Content == "More" {
			w.Write([]byte(`{"choices":[{"message":{"content":"partial"},"finish_reason":"length"}]}`))
			return
		}
		if !strings.Contains(request.Messages[0].Content, "Simplified Chinese") {
			t.Error("wrong direction")
		}
		w.Write([]byte(`{"choices":[{"message":{"content":"约 2 分钟"},"finish_reason":"stop"}]}`))
	}))
	defer server.Close()
	model := configuredTranslator("", server.URL, "local-model")
	if got, err := model.translate(t.Context(), "en", "about 2 min"); err != nil || got != "约 2 分钟" {
		t.Fatal(got, err)
	}
	if _, err := model.translate(t.Context(), "en", "More"); err == nil {
		t.Fatal("accepted truncated model response")
	}
}

func TestTranslationService(t *testing.T) {
	_, store, _ := newTestAdmin(t)
	device := strings.Repeat("a", 64)
	token, _, err := store.Register("translator", "password1", device, license.DeviceMeta{}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var in map[string]string
		if r.URL.Path != "/translate" || r.Method != "POST" || r.Header.Get("Authorization") != "" || json.NewDecoder(r.Body).Decode(&in) != nil || len(in) != 4 || in["format"] != "text" || in["source"] != "zh" || in["target"] != "en" {
			t.Error("invalid upstream request")
		}
		if in["q"] == "出错" {
			http.Error(w, "secret upstream response", 500)
			return
		}
		writeJSON(w, 200, map[string]string{"translatedText": "Hello"})
	}))
	defer upstream.Close()
	t.Setenv("CCBOX_LIBRETRANSLATE_URL", upstream.URL)
	mux := http.NewServeMux()
	api := registerAccountAPI(mux, store)
	call := func(auth, source, text string, status int) {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"source": source, "text": text, "device": device})
		req := httptest.NewRequest("POST", "/v1/account/translate", strings.NewReader(string(b)))
		req.Header.Set("Authorization", "Bearer "+auth)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != status || strings.Contains(w.Body.String(), "secret") || (status == 200 && !strings.Contains(w.Body.String(), "Hello")) {
			t.Fatalf("unexpected %d %s", w.Code, w.Body.String())
		}
	}
	call("", "zh", "你好", 401)
	call(token, "de", "Hallo", 400)
	call(token, "zh", strings.Repeat("中", 1601), 400)
	call(token, "zh", "你好", 200)
	call(token, "zh", "出错", 503)
	for i := 0; i < 3; i++ {
		api.translator.replies <- struct{}{}
	}
	call(token, "en", "Long answer", 503)
	call(token, "zh", "你好", 200)
	for i := 0; i < cap(api.translator.slots); i++ {
		api.translator.slots <- struct{}{}
	}
	call(token, "zh", "你好", 503) // Busy slots are temporary, not a per-account quota failure.
	api.translator = nil
	call(token, "zh", "你好", 503)
	if calls != 3 {
		t.Fatal(calls)
	}
}

func TestLiveLibreTranslate(t *testing.T) {
	endpoint := os.Getenv("CCBOX_TEST_LIBRETRANSLATE")
	if endpoint == "" {
		t.Skip("local LibreTranslate fixture not running")
	}
	_, store, _ := newTestAdmin(t)
	device := strings.Repeat("b", 64)
	token, _, err := store.Register("translation-live", "password1", device, license.DeviceMeta{}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CCBOX_LIBRETRANSLATE_URL", endpoint)
	mux := http.NewServeMux()
	registerAccountAPI(mux, store)
	for _, tc := range []struct{ source, text string }{
		{"zh", "请帮我分析这段代码。"}, {"en", "Hello, how can I help you today?"},
	} {
		payload, _ := json.Marshal(map[string]string{"source": tc.source, "text": tc.text, "device": device})
		r := httptest.NewRequest("POST", "/v1/account/translate", strings.NewReader(string(payload)))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		var out struct{ Text string }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Text == "" || out.Text == tc.text {
			t.Fatalf("translation failed (%d)", w.Code)
		}
		t.Log(tc.source, out.Text)
	}
}

func TestTranslationRejectsExternalDestinations(t *testing.T) {
	for _, endpoint := range []string{"", "http://localhost:5500", "http://127.0.0.1:5000/foo", "http://127.0.0.1:5500?x=1", "http://127.0.0.1:5500@external.invalid", "https://example.org:443"} {
		if newTranslator(endpoint) != nil {
			t.Errorf("accepted %q", endpoint)
		}
	}
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Redirect(w, r, "/redirect", http.StatusTemporaryRedirect)
	}))
	defer upstream.Close()
	if _, err := newTranslator(upstream.URL).translate(t.Context(), "zh", "你好"); err == nil || calls != 1 {
		t.Error("followed or accepted a redirect")
	}
}
