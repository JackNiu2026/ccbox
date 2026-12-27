package workbench

import (
	"encoding/json"
	"github.com/sylvinus/agent-vm/internal/promotion"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPromotionLocalHandoff(t *testing.T) {
	s := onlineTestServer(t)
	if err := s.account.createAccount("promo-test", "password1", "", false); err != nil {
		t.Fatal(err)
	}
	original := activationHTTP
	defer func() { activationHTTP = original }()
	var calls, opens int
	const valid = "https://shop.example.com/?ref=ccbox"
	target := valid
	activationHTTP = &http.Client{Transport: activationTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		raw, _ := io.ReadAll(r.Body)
		if r.URL.Path != promotion.Endpoint || r.Header.Get("Authorization") != "" || string(raw) != `{"action":"open","target":"ticket"}` {
			t.Fatalf("unexpected egress %s", raw)
		}
		w := httptest.NewRecorder()
		jsonReply(w, map[string]string{"id": "abc", "domain": "shop.example.com", "url": target})
		return w.Result(), nil
	})}
	check := func(trusted bool, domain string, code int) {
		t.Helper()
		data, _ := json.Marshal(map[string]string{"id": "abc", "action": "open", "target": "ticket", "domain": domain})
		r := httptest.NewRequest("POST", "/api/account/promotions", strings.NewReader(string(data)))
		r.Header.Set("Content-Type", "application/json")
		if trusted {
			r.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: trustedViewProof(s.token)})
		}
		w := httptest.NewRecorder()
		s.promotionRequest(w, r, func(link string) error {
			opens++
			if link != valid {
				t.Fatal("invalid target")
			}
			return nil
		})
		if w.Code != code || strings.Contains(w.Body.String(), "ref=") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	check(false, "shop.example.com", 403)
	s.clientOnly = true
	check(true, "shop.example.com", 403)
	s.clientOnly = false
	if calls != 0 {
		t.Fatal("untrusted request sent")
	}
	check(true, "other.example.com", 409)
	target = "https://shop.example.com@other.example.com"
	check(true, "shop.example.com", 409)
	target = valid
	check(true, "shop.example.com", 200)
	if opens != 1 {
		t.Fatal(opens)
	}
}
