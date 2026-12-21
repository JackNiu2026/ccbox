package workbench

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTrialOutageDoesNotPromiseFreeTrial(t *testing.T) {
	oldKey, oldURL := licensePublicKey, licenseEndpoint
	defer func() { licensePublicKey = oldKey; licenseEndpoint = oldURL }()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "test temporary service interruption", 503)
	}))
	defer srv.Close()
	licenseEndpoint = srv.URL + "/v1/redeem"
	licensePublicKey = "test-only-configuration"
	s, _ := interfaceMonitorServer(t)
	var err error
	s.account, err = loadLocalAccount(s.profile)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.account.trustedLogin("create", "", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/api/desktop-license", nil)
	req.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: trustedViewProof(s.token)})
	w := httptest.NewRecorder()
	s.desktopLicense(w, req)
	var v licenseView
	if err = json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	err = s.admitStartup()

	if w.Code != 200 || v.State != "trial_offline" || err == nil {
		t.Errorf("service failure shown as inactive")
	}
}
