package workbench

import (
	"context"
	"encoding/base64"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAIPlanExpiresOnRevocationOrChange(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	client := aiClient{Provider: "codex", Version: "1.0", Installed: true}
	plan := aiPlan{epoch: ctx, previous: "1.0", expires: time.Now().Add(time.Minute)}
	if !plan.matches(client, ctx) || plan.matches(client, t.Context()) {
		t.Fatal("wrong unlock scope")
	}
	client.External = true
	if plan.matches(client, ctx) {
		t.Fatal("external package")
	}
	client.External = false
	client.Session = &aiSession{aiS, aiA}
	if plan.matches(client, ctx) {
		t.Fatal("running session")
	}
	client.Session = nil
	client.Version = "1.2"
	if plan.matches(client, ctx) {
		t.Fatal("changed version")
	}
	client.Version = "1.0"
	plan.expires = time.Now().Add(-time.Second)
	if plan.matches(client, ctx) {
		t.Fatal("expired plan")
	}
	plan.expires = time.Now().Add(time.Minute)
	cancel()
	if plan.matches(client, ctx) {
		t.Fatal("revoked plan")
	}
}

func TestAICommitAuthorizationExpiresWithProxy(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	proxy := maintenanceProxy{clientOrigin: aiOrigin("codex"), ctx: ctx, token: "test"}
	req := httptest.NewRequest("HEAD", "http://ccbox.invalid/commit", nil)
	check := func(want int) {
		t.Helper()
		w := httptest.NewRecorder()
		proxy.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatal(w.Code)
		}
	}
	check(407)
	req.Header.Set("Proxy-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("cage-install:test")))
	check(204)
	cancel()
	check(403)
}

func TestAIRestrictedMaintenanceOrigins(t *testing.T) {
	for _, id := range []string{"codex", "antigravity"} {
		p := &maintenanceProxy{clientOrigin: aiOrigin(id)}
		for _, host := range []string{"github.com", "downloads.claude.ai", "deb.debian.org", "us-central1-apt.pkg.dev", "persistent.oaistatic.com", "us-central1-apt.pkg.dev.invalid"} {
			if p.allowed(host+":443", true) != (host == "deb.debian.org" || host == aiOrigin(id)) || p.allowed(host+":80", false) || p.allowed(host+":444", true) {
				t.Fatal(id, host)
			}
		}
		if maintenanceDestination(aiOrigin(id)+":443", true) {
			t.Fatal("vendor leaked into ordinary maintenance")
		}
	}
}
func TestAIPlanStrictInput(t *testing.T) {
	hash := strings.Repeat("a", 64)
	good := "PLAN " + hash + " 1.2.0-1 1048576 1024 2 true"
	p, err := parseAIPlan(good)
	if err != nil || !aiID.MatchString(p.ID) || !p.CanUpdate || !p.expires.After(time.Now()) || !strings.Contains(p.Summary, "1.0 MiB") {
		t.Fatal(err, p)
	}
	for _, bad := range []string{"", good + " private", strings.Replace(good, hash, "bad", 1), strings.Replace(good, "1024", "-1", 1), strings.Replace(good, "true", "1", 1), strings.Replace(good, "1.2.0-1", "1;exit", 1)} {
		if _, err := parseAIPlan(bad); err == nil {
			t.Fatal(bad)
		}
	}
	for _, action := range []string{"install", "update", "repair", "remove"} {
		req := aiMaintenanceRequest{Action: action, RequestID: "request-test"}
		if req.valid() {
			t.Fatal("missing plan", action)
		}
		req.PlanID = aiS
		if !req.valid() {
			t.Fatal(action)
		}
	}
}
