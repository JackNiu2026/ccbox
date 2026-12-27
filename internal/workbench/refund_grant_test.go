package workbench

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sylvinus/agent-vm/internal/license"
)

func refundBuyer(t *testing.T) (*Server, *license.Store, string, string, string) {
	t.Helper()
	store, public, err := license.NewPaymentSandbox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = store.OpenCommerce(); err != nil {
		t.Fatal(err)
	}
	key, client := licensePublicKey, activationHTTP
	t.Cleanup(func() { store.CloseCommerce(); licensePublicKey, activationHTTP = key, client })
	licensePublicKey = base64.RawURLEncoding.EncodeToString(public)
	activationHTTP = fakeAccountService(t, store)
	s := onlineTestServer(t)
	if err = s.createWithOnline("register", "refund-test", "password1", "", httptest.NewRequest("POST", "/", nil)); err != nil {
		t.Fatal(err)
	}
	rec, token, err := s.onlineSession()
	if err != nil || rec == nil {
		t.Fatal(err)
	}
	device, err := license.DeviceID()
	if err != nil {
		t.Fatal(err)
	}
	return s, store, token, rec.User, device
}

func TestRefundAfterPaymentAndRestart(t *testing.T) {
	s, store, token, user, device := refundBuyer(t)
	now := time.Now().Truncate(time.Second)
	items, err := store.ShopOrders(user, "create", "ccbox-7d", 1, now)
	if err != nil || len(items) != 1 {
		t.Fatal(err)
	}
	id := items[0].ID
	if err = store.PayLicense(token, device, user, id, "mock", now); err != nil {
		t.Fatal(err)
	}
	view, err := s.refreshOnlineGrant(context.Background())
	if err != nil || view.State != "active" || view.AccountExpires != now.Add(7*24*time.Hour).Unix() {
		t.Fatal(view, err)
	}
	if view.Expires > time.Now().Add(24*time.Hour).Unix() {
		t.Error("shop credential exceeds one day")
	}
	if err = store.RequestRefund(token, device, user, id, now); err != nil {
		t.Fatal(err)
	}
	if err = store.ReviewRefund(user, id, true, now); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/api/account/store", strings.NewReader(`{"action":"list","username":"refund-test","revision":1}`))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: trustedViewProof(s.token)})
	w := httptest.NewRecorder()
	s.serviceStore(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"refunded"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, client := range []*Server{s, {profile: s.profile, account: s.account}} {
		if client.requireLicense() == nil || client.admitStartup() == nil {
			t.Error("refunded device admitted")
		}
		if !client.trialBlocked("/api/terminals", "POST") || client.trialBlocked("/api/projects/save", "POST") {
			t.Error("workload gate")
		}
	}
}

func TestRefundLegacyAccountAndIndependentCode(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	old := licensePublicKey
	t.Cleanup(func() { licensePublicKey = old })
	licensePublicKey = base64.RawURLEncoding.EncodeToString(pub)
	store := license.NewStore(t.TempDir(), priv)
	s := onlineTestServer(t)
	device, _ := license.DeviceID()
	now := time.Now()
	token, u, err := store.Register("refund-legacy", "password1", device, license.DeviceMeta{}, now)
	if err != nil {
		t.Fatal(err)
	}
	code, _ := store.Issue()
	if _, err = store.RedeemToAccount(token, device, code, now); err != nil {
		t.Fatal(err)
	}
	signed, _, err := store.AccountGrant(token, device, now)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.profile, "license.json")
	if err = writePrivate(path, signed); err != nil {
		t.Fatal(err)
	}
	if err = writePrivate(s.onlinePath(), onlineRecord{Version: 1, User: u.ID, Expires: now.Unix()}); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.licenseStatus(); v.State == "active" {
		t.Error("legacy expiry ignored")
	}
	code, _ = store.IssueForDays(7)
	offline, err := store.Redeem(code, device, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = writePrivate(path, offline); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.licenseStatus(); v.State != "active" {
		t.Fatal("independent code lost")
	}
	data, _ := os.ReadFile(path)
	var got string
	if json.Unmarshal(data, &got) != nil || got != offline {
		t.Fatal("standalone token modified")
	}
}

func TestRefundOfflineGraceThenAuthoritativeDenial(t *testing.T) {
	s, store, token, user, device := refundBuyer(t)
	now := time.Now().Truncate(time.Second)
	orders, err := store.ShopOrders(user, "create", "ccbox-30d", 1, now)
	if err != nil {
		t.Fatal(err)
	}
	id := orders[0].ID
	if err = store.PayLicense(token, device, user, id, "mock", now); err != nil {
		t.Fatal(err)
	}
	view, err := s.refreshOnlineGrant(t.Context())
	if err != nil || view.AccountExpires != now.Add(30*24*time.Hour).Unix() || view.Expires > time.Now().Add(24*time.Hour).Unix() {
		t.Fatal(view, err)
	}
	if err = store.RequestRefund(token, device, user, id, now); err != nil {
		t.Fatal(err)
	}
	if err = store.ReviewRefund(user, id, true, now); err != nil {
		t.Fatal(err)
	}
	online := activationHTTP
	activationHTTP = &http.Client{Transport: activationTransport(func(*http.Request) (*http.Response, error) { return nil, errOnlineNetwork })}
	restarted := &Server{profile: s.profile, account: s.account}
	if err = restarted.requireLicense(); err != nil {
		t.Fatal("network outage damaged signed grant", err)
	}
	activationHTTP = online
	if err = restarted.admitStartup(); err == nil {
		t.Fatal("startup ignored server denial")
	}
	if v, e := restarted.licenseStatus(); e != nil || v.State != "expired" {
		t.Fatal(v, e)
	}
	if !restarted.trialBlocked("/api/terminals", "POST") {
		t.Fatal("new job admitted after denial")
	}
	code, err := store.IssueForDays(30)
	if err != nil {
		t.Fatal(err)
	}
	next, err := restarted.redeemOnline(t.Context(), code)
	if err != nil || next.State != "active" || next.Expires < time.Now().Add(license.AccountGrantTerm-time.Minute).Unix() {
		t.Fatal("subsequent code blocked", next, err)
	}
}

func TestRefundKeepsStackedCodeAndStandalone(t *testing.T) {
	s, store, token, user, device := refundBuyer(t)
	now := time.Now().Truncate(time.Second)
	independent, err := store.IssueForDays(7)
	if err != nil {
		t.Fatal(err)
	}
	standalone, err := store.Redeem(independent, device, now)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.profile, "license.json")
	if err = writePrivate(path, standalone); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	code, err := store.IssueForDays(30)
	if err != nil {
		t.Fatal(err)
	}
	original, err := store.RedeemToAccount(token, device, code, now)
	if err != nil {
		t.Fatal(err)
	}
	orders, err := store.ShopOrders(user, "create", "ccbox-7d", 1, now)
	if err != nil {
		t.Fatal(err)
	}
	id := orders[0].ID
	if err = store.PayLicense(token, device, user, id, "mock", now); err != nil {
		t.Fatal(err)
	}
	current, err := s.refreshOnlineGrant(t.Context())
	if err != nil || current.AccountExpires != original.Expires+7*86400 {
		t.Fatal(current, err)
	}
	rec, _ := s.loadOnlineRecord()
	g, err := verifyLicense(rec.Grant, device)
	if err != nil || !g.Shop || g.Expires < now.Add(license.AccountGrantTerm).Unix() {
		t.Fatal("code grace shortened", err)
	}
	if err = store.RequestRefund(token, device, user, id, now); err != nil {
		t.Fatal(err)
	}
	if err = store.ReviewRefund(user, id, true, now); err != nil {
		t.Fatal(err)
	}
	after, err := s.refreshOnlineGrant(t.Context())
	if err != nil || after.State != "active" || after.AccountExpires != original.Expires {
		t.Fatal("code term changed", after, err)
	}
	if err = s.clearOnlineSession(); err != nil {
		t.Fatal(err)
	}
	if r, _, e := s.onlineSession(); e != nil || r != nil {
		t.Fatal("session survived logout")
	}
	if r, e := s.readGrantRecord(); e != nil || r == nil || r.Username != "" || len(r.Sealed) > 0 || len(r.Nonce) > 0 || r.Grant == "" {
		t.Fatal("incorrect offline grant after logout")
	}
	raw, _ := os.ReadFile(path)
	if string(raw) != string(before) || s.requireLicense() != nil {
		t.Fatal("standalone activation was replaced")
	}
}

func TestRefundRefusesUnrelatedAndMalformedGrant(t *testing.T) {
	s, store, _, user, device := refundBuyer(t)
	now := time.Now()
	code, _ := store.IssueForDays(7)
	if _, err := s.redeemOnline(t.Context(), code); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(s.onlinePath())
	other, info, err := store.Register("other-buyer", "password2", device, license.DeviceMeta{}, now)
	if err != nil {
		t.Fatal(err)
	}
	code, _ = store.IssueForDays(7)
	if _, err = store.RedeemToAccount(other, device, code, now); err != nil {
		t.Fatal(err)
	}
	signed, _, err := store.AccountGrant(other, device, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{signed, "invalid"} {
		activationHTTP = &http.Client{Transport: activationTransport(func(*http.Request) (*http.Response, error) {
			w := httptest.NewRecorder()
			jsonReply(w, map[string]any{"token": bad, "account": onlineAccount{ID: user, Expires: now.Add(30 * 24 * time.Hour).Unix()}})
			return w.Result(), nil
		})}
		if _, err = s.refreshOnlineGrant(t.Context()); err == nil {
			t.Fatal("accepted invalid grant", info.ID)
		}
		after, _ := os.ReadFile(s.onlinePath())
		if string(before) != string(after) {
			t.Fatal("prior license was modified")
		}
	}
}

func TestRefundMissingOrderExpiryAndReloginKeepVerifiedGrant(t *testing.T) {
	s, store, token, user, _ := refundBuyer(t)
	code, err := store.IssueForDays(7)
	if err != nil {
		t.Fatal(err)
	}
	v, err := s.redeemOnline(t.Context(), code)
	if err != nil {
		t.Fatal(err)
	}
	activationHTTP = &http.Client{Transport: activationTransport(func(*http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		jsonReply(w, map[string]any{"orders": []license.Order{{Product: license.Product{Kind: license.LicenseProduct}, Status: "refunded", Payment: &license.Payment{}}}})
		return w.Result(), nil
	})}
	r := httptest.NewRequest("POST", "/api/account/store", strings.NewReader(`{"action":"list","username":"refund-test","revision":1}`))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: trustedViewProof(s.token)})
	w := httptest.NewRecorder()
	s.serviceStore(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"sync_pending":true`) {
		t.Error("missing expiry must trigger sync pending", w.Code)
	}
	if status, _ := s.licenseStatus(); status.State != "active" || status.Expires != v.Expires {
		t.Fatal("incomplete order reply shortened a code")
	}
	if err = s.clearOnlineSession(); err != nil {
		t.Fatal(err)
	}
	if err = s.saveOnlineSession(onlineAuthReply{Token: token, Account: onlineAccount{ID: user, Username: "refund-test", Expires: v.AccountExpires}}); err != nil {
		t.Fatal(err)
	}
	if status, _ := s.licenseStatus(); status.State != "active" || status.Expires != v.Expires {
		t.Fatal("same account lost grant on login during outage")
	}
}

func TestRefundBackgroundRecheckWithoutOpeningStore(t *testing.T) {
	s, store, token, user, device := refundBuyer(t)
	now := time.Now().Truncate(time.Second)
	orders, err := store.ShopOrders(user, "create", "ccbox-7d", 1, now)
	if err != nil || len(orders) != 1 {
		t.Fatal(err)
	}
	id := orders[0].ID
	if err = store.PayLicense(token, device, user, id, "mock", now); err != nil {
		t.Fatal(err)
	}
	if _, err = s.refreshOnlineGrant(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err = store.RequestRefund(token, device, user, id, now); err != nil {
		t.Fatal(err)
	}
	if err = store.ReviewRefund(user, id, true, now); err != nil {
		t.Fatal(err)
	}
	s.refreshGrantIfDue(t.Context(), true)
	if status, err := s.licenseStatus(); err != nil || status.State != "expired" || !s.trialBlocked("/api/terminals", "POST") {
		t.Fatalf("scheduled refund check failed: %v %v", status, err)
	}
}
