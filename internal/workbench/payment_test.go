package workbench

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Set CCBOX_TEST_PAYMENT_SERVER to the freshly built ccbox-license binary.
// The only settings we override are test-process globals, never release flags.
func TestPaymentDesktop(t *testing.T) {
	binary := os.Getenv("CCBOX_TEST_PAYMENT_SERVER")
	if binary == "" {
		t.Skip("run scripts/test-payment.ps1 for the isolated browser checkout")
	}
	cmd := exec.CommandContext(t.Context(), binary, "sandbox", t.TempDir())
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	var info struct {
		URL      string
		Key      string
		Password string
	}
	if err = json.NewDecoder(stdout).Decode(&info); err != nil || !strings.HasPrefix(info.URL, "http://127.0.0.1:") || info.Key == "" {
		t.Fatal("sandbox startup", err)
	}
	oldKey, oldURL := licensePublicKey, licenseEndpoint
	defer func() { licensePublicKey, licenseEndpoint = oldKey, oldURL }()
	licensePublicKey, licenseEndpoint = info.Key, info.URL+"/v1/redeem"
	s := onlineTestServer(t)
	request := httptest.NewRequest(http.MethodPost, "/api/account/create", nil)
	if err = s.createWithOnline("register", "payment-buyer", "password1", "", request); err != nil {
		t.Fatal(err)
	}
	if v, err := s.licenseStatus(); err != nil || v.State != "inactive" {
		t.Fatal(v, err)
	}
	// Drop only the first post-payment grant fetch, after the server has
	// committed the receipt. Retrying must not pay for the same order again.
	original := activationHTTP
	defer func() { activationHTTP = original }()
	var interrupted atomic.Bool
	activationHTTP = &http.Client{Timeout: 12 * time.Second, Transport: activationTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/v1/account/grant" && !interrupted.Swap(true) {
			return nil, errOnlineNetwork
		}
		return http.DefaultTransport.RoundTrip(r)
	})}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/account/store", s.serviceStore)
	// Exercise the verified handoff without opening an external site.
	var referrals atomic.Int32
	mux.HandleFunc("/api/account/promotions", func(w http.ResponseWriter, r *http.Request) {
		s.promotionRequest(w, r, func(link string) error {
			if link != "https://shop.example.com/ccbox?ref=demo" {
				t.Error("unexpected referral destination")
			}
			referrals.Add(1)
			return nil
		})
	})
	mux.HandleFunc("/api/desktop-license", s.desktopLicense)
	local := httptest.NewServer(mux)
	defer local.Close()
	root, err := filepath.Abs("../../ui")
	if err != nil {
		t.Fatal(err)
	}
	browser := exec.CommandContext(t.Context(), "node", "scripts/payment-smoke.mjs")
	browser.Dir = root
	browser.Stdout, browser.Stderr = os.Stdout, os.Stderr
	browser.Env = append(os.Environ(), "CCBOX_TEST_DESKTOP="+local.URL, "CCBOX_TEST_COOKIE="+s.cookieName()+"-desktop="+trustedViewProof(s.token), "CCBOX_TEST_ADMIN="+info.URL, "CCBOX_TEST_PASSWORD="+info.Password)
	if err = browser.Run(); err != nil {
		t.Fatal(err)
	}
	if referrals.Load() != 1 {
		t.Fatalf("expected one confirmed referral, got %d", referrals.Load())
	}
	record, err := s.loadOnlineRecord()
	if err != nil || record == nil || record.Expires < time.Now().Add(7*24*time.Hour-15*time.Minute).Unix() {
		t.Fatal("missing account term", err)
	}
	if v, err := s.licenseStatus(); err != nil || v.State != "active" {
		t.Fatal("missing signed device grant", v, err)
	}
}
