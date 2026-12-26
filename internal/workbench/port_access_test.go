package workbench

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPortDesktopTransferRequiresOriginalView(t *testing.T) {
	s := testServer(t)
	for _, path := range []string{"/api/input/paste/start", "/api/input/paste/cancel", "/api/input/image", "/api/input/files/start", "/api/input/files/finish", "/api/input/files/cancel"} {
		if w := request(s, "POST", path, s.origin, `{"target":"desktop","desktop":"2"}`, true); w.Code != http.StatusNotFound {
			t.Errorf("%s ordinary session reached numbered desktop handling: %d", path, w.Code)
		}
	}
	if w := request(s, "POST", "/api/input/paste/start", s.origin, `{"target":"desktop"}`, true); w.Code != http.StatusConflict {
		t.Fatalf("primary desktop readiness changed: %d", w.Code)
	}
}

func TestPortDesktopAcceptsLocalProofOnlyForValidTargets(t *testing.T) {
	s := testServer(t)
	r := httptest.NewRequest("POST", s.origin+"/api/input/files/start", nil)
	r.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: trustedViewProof(s.token)})
	for _, slot := range []string{"", "2", "3", "4"} {
		if !s.allowDesktopTransfer(r, "desktop", slot) {
			t.Errorf("trusted desktop %q refused", slot)
		}
	}
	if s.allowDesktopTransfer(r, "browser", "2") || s.allowDesktopTransfer(r, "desktop", "5") {
		t.Fatal("invalid destination accepted")
	}
	s.clientOnly = true
	if s.allowDesktopTransfer(r, "desktop", "2") {
		t.Fatal("client-only view accepted a local desktop instance")
	}
}

func TestPortDesktopUploadRefusesUntrustedViewWithoutConsumingBinding(t *testing.T) {
	s := testServer(t)
	s.ready = true
	if !s.bindTransfer(testBrowserFileID, transferOwner{slot: "3"}, time.Now()) {
		t.Fatal("could not bind transfer")
	}
	w := request(s, "POST", "/api/input/files/desktop/"+testBrowserFileID+"?name=test.txt", s.origin, "test", true)
	if w.Code != http.StatusNotFound {
		t.Fatalf("upload reached numbered desktop: %d", w.Code)
	}
	if slot, ok := s.fileTransferSlot(testBrowserFileID); !ok || slot != "3" {
		t.Fatal("untrusted upload consumed the original binding")
	}
}

func TestPortShareRecoveryRequiresTrustedViewBeforeParsing(t *testing.T) {
	s := testServer(t)
	if w := request(s, "POST", "/api/safety/repair-share", s.origin, `{"path":"ignored"}`, true); w.Code != http.StatusForbidden {
		t.Fatalf("ordinary session reached share recovery handler: %d", w.Code)
	}
}
