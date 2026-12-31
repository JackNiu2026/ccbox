package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode"

	"github.com/sylvinus/agent-vm/internal/host"
	"github.com/sylvinus/agent-vm/internal/license"
)

func TestTranslationPrivateKey(t *testing.T) {
	t.Setenv("CCBOX_DEEPSEEK_API_KEY", "")
	dir := t.TempDir()
	if key, err := translationKey(dir); err != nil || key != "" {
		t.Fatal("legacy configuration")
	}
	path := filepath.Join(dir, "deepseek.key")
	if err := host.CreatePrivateFile(path, []byte("sk-fixture\n")); err != nil {
		t.Fatal(err)
	}
	if key, err := translationKey(dir); err != nil || key != "sk-fixture" {
		t.Fatal("private file ignored", err)
	}
	if err := os.WriteFile(path, []byte("sk-first\nsk-second"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := translationKey(dir); err == nil {
		t.Fatal("accepted malformed key")
	}
	t.Setenv("CCBOX_DEEPSEEK_API_KEY", "environment")
	if key, err := translationKey(dir); err != nil || key != "environment" {
		t.Fatal("environment precedence")
	}
}

func TestDeepSeekTranslation(t *testing.T) {
	var fallbackCalls atomic.Int32
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fallbackCalls.Add(1)
		var in map[string]string
		if r.Header.Get("Authorization") != "" || r.URL.Path != "/translate" ||
			json.NewDecoder(r.Body).Decode(&in) != nil || len(in) != 4 || in["q"] != "Check this." || in["target"] != "zh" {
			t.Error("credentials or invalid payload reached local fallback")
		}
		writeJSON(w, 200, map[string]string{"translatedText": "本地翻译"})
	}))
	defer local.Close()
	if deepSeekTranslator(local.URL, "  ") != nil || deepSeekTranslator("https://example.org", "fixture") != nil {
		t.Fatal("accepted missing credentials or remote fallback")
	}
	_, store, _ := newTestAdmin(t)
	device := strings.Repeat("a", 64)
	token, _, err := store.Register("dsfixture", "password1", device, license.DeviceMeta{}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CCBOX_DEEPSEEK_API_KEY", "fixture")
	t.Setenv("CCBOX_LIBRETRANSLATE_URL", local.URL)
	mux := http.NewServeMux()
	api := registerAccountAPI(mux, store)
	m := api.deepSeek
	if m == nil || m.slots != api.translator.slots || m.replies != api.translator.replies {
		t.Fatal("missing shared translation budget")
	}
	var calls int
	var status int
	var body string
	m.client.Transport = releaseTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		data, _ := io.ReadAll(r.Body)
		var in struct {
			Model    string
			Thinking struct{ Type string }
			Messages []struct{ Role, Content string }
		}
		if r.URL.String() != "https://api.deepseek.com/chat/completions" || r.Header.Get("Authorization") != "Bearer fixture" ||
			strings.Contains(string(data), token) || strings.Contains(string(data), device) ||
			json.Unmarshal(data, &in) != nil || in.Model != "deepseek-flash" || in.Thinking.Type != "disabled" ||
			len(in.Messages) != 2 || in.Messages[1].Content != "Check this." || !strings.Contains(in.Messages[0].Content, "Simplified Chinese") {
			t.Fatal("invalid remote translation request")
		}
		if status == 0 {
			return nil, context.DeadlineExceeded
		}
		w := httptest.NewRecorder()
		w.Header().Set("Location", local.URL+"/redirect")
		w.WriteHeader(status)
		w.WriteString(body)
		return w.Result(), nil
	})
	check := func(provider, want string) {
		t.Helper()
		payload, _ := json.Marshal(map[string]string{"source": "en", "text": "Check this.", "device": device})
		r := httptest.NewRequest("POST", "/v1/account/translate", strings.NewReader(string(payload)))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("X-CCBox-Translation", provider)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 200 || !strings.Contains(w.Body.String(), want) || strings.Contains(w.Body.String(), "fixture") {
			t.Fatal("unexpected translation response", w.Code)
		}
	}
	check("", "本地翻译")
	check("unknown", "本地翻译")
	if calls != 0 {
		t.Fatal("legacy client sent data to remote provider")
	}
	status, body = 200, `{"choices":[{"finish_reason":"stop","message":{"content":"检查一下。"}}]}`
	check("deepseek", "检查一下。")
	if calls != 1 || fallbackCalls.Load() != 2 {
		t.Fatal("incorrect primary route")
	}
	for _, tc := range []struct {
		code  int
		reply string
	}{
		{0, ""}, {307, ""}, {401, "fixture"}, {429, ""}, {503, ""}, {200, "bad JSON"},
		{200, `{"choices":[{"finish_reason":"length","message":{"content":"检查"}}]}`},
		{200, `{"choices":[{"finish_reason":"stop","message":{"content":"Check this."}}]}`},
		{200, `{"choices":[{"finish_reason":"stop","message":{"content":"<think>推理</think>"}}]}`},
	} {
		status, body = tc.code, tc.reply
		before, localBefore := calls, fallbackCalls.Load()
		check("deepseek", "本地翻译")
		if calls != before+1 || fallbackCalls.Load() != localBefore+1 {
			t.Fatal("expected exactly one fallback")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	m.client.Transport = releaseTransport(func(*http.Request) (*http.Response, error) { cancel(); return nil, context.Canceled })
	before := fallbackCalls.Load()
	if _, err := m.translate(ctx, "en", "Check this."); !errors.Is(err, errTranslation) || fallbackCalls.Load() != before {
		t.Fatal("retried a canceled translation")
	}
}

// Opt-in. Never log credentials or remote response bodies. Do not use the
// fallback here: a working local model must not mask a broken primary.
func TestLiveDeepSeek(t *testing.T) {
	key := os.Getenv("CCBOX_TEST_DEEPSEEK_KEY")
	if key == "" {
		t.Skip("no isolated DeepSeek key")
	}
	m := deepSeekTranslator("http://127.0.0.1:5500", key)
	if m == nil {
		t.Fatal("invalid configuration")
	}
	transport := m.client.Transport
	m.client.Transport = releaseTransport(func(r *http.Request) (*http.Response, error) {
		res, err := transport.RoundTrip(r)
		if res != nil {
			t.Log("HTTP", res.StatusCode)
		} else {
			t.Logf("network failure: %T", err)
		}
		return res, err
	})
	for _, tc := range []struct {
		source, text string
		script       *unicode.RangeTable
	}{
		{"en", "The files pass every check. The preview has not changed in 2 minutes.", unicode.Han},
		{"zh", "请检查这 2 个文件，不要修改。", unicode.Latin},
	} {
		got, err := m.request(t.Context(), tc.source, tc.text)
		if err != nil || !strings.Contains(got, "2") || strings.Contains(got, "支票") ||
			strings.IndexFunc(got, func(r rune) bool { return unicode.Is(tc.script, r) }) < 0 {
			t.Fatalf("live %s translation failed", tc.source)
		}
	}
}
