//go:build !ccbox_payment_sandbox

package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sylvinus/agent-vm/internal/license"
)

func TestProductionOrdersAllowHistoryButNoCheckout(t *testing.T) {
	_, store, _ := newTestAdmin(t)
	if err := store.OpenCommerce(); err != nil {
		t.Fatal(err)
	}
	defer store.CloseCommerce()
	mux := http.NewServeMux()
	registerAccountAPI(mux, store)
	device := strings.Repeat("a", 64)
	now := time.Now()
	token, u, err := store.Register("rc-production", "password1", device, license.DeviceMeta{}, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		action, channel string
		status          int
	}{
		{"create", "", 501}, {"pay", "mock", 501}, {"pay", "wechat", 501}, {"pay", "alipay", 501}, {"refund", "", 501}, {"list", "", 200},
	} {
		body, _ := json.Marshal(map[string]string{"username": u.Username, "device": device, "action": tc.action, "target": "ccbox-7d", "revision": "1", "channel": tc.channel})
		req := httptest.NewRequest("POST", "/v1/account/orders", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Fatalf("%s/%s = %d", tc.action, tc.channel, w.Code)
		}
		if tc.action == "list" {
			var list struct {
				Mock   *bool           `json:"mock_payments"`
				Orders []license.Order `json:"orders"`
			}
			if json.Unmarshal(w.Body.Bytes(), &list) != nil || list.Mock == nil || *list.Mock || len(list.Orders) != 0 {
				t.Fatal("unexpected production history or mock flag")
			}
		}
	}
	current, err := store.Account(token, device, now)
	if err != nil || current.Expires != u.Expires {
		t.Fatal("blocked checkout changed expiry")
	}
}

func TestProductionBinaryRejectsSandboxCommand(t *testing.T) {
	// A non-existent parent also keeps this safe if the old handler returns.
	err := run([]string{"sandbox", filepath.Join(t.TempDir(), "missing")})
	if err == nil || !strings.Contains(err.Error(), "sandbox unavailable") {
		t.Fatalf("should reject before accessing sandbox storage: %v", err)
	}
}
