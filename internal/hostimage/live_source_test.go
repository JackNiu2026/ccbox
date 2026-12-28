package hostimage_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/hostimage"
)

// Opt-in integration uses a caller-created private directory. It never boots
// a VM or reads a user's personal data. Media downloads require a second opt-in.
func TestLiveHostSource(t *testing.T) {
	dir := os.Getenv("CAGE_TEST_HOST_SOURCE")
	if dir == "" {
		t.Skip("set CAGE_TEST_HOST_SOURCE to a private test directory")
	}
	if !filepath.IsAbs(dir) {
		t.Fatal("absolute test directory required")
	}
	host, err := hostimage.Host(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if hostimage.IsLinux(host.System) {
		t.Skip("Linux live source uses bundled template through the workbench")
	}
	var transport *http.Transport
	if config := os.Getenv("CAGE_TEST_HOST_CONFIG"); config != "" {
		cfg, err := cage.Load(config)
		if err != nil {
			t.Fatal(err)
		}
		egress, err := cage.NewEgress(cfg)
		if err != nil {
			t.Fatal(err)
		}
		transport = &http.Transport{Proxy: nil, DialContext: egress.DialContext}
		defer transport.CloseIdleConnections()
	}
	var roundTripper http.RoundTripper
	if transport != nil {
		roundTripper = transport
	}
	plan, err := hostimage.Resolve(t.Context(), host, dir, dir, nil, roundTripper)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.MarshalIndent(plan, "", "  ")
	t.Log(runtime.GOOS, string(data))
	if err = os.WriteFile(filepath.Join(dir, "plan.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("CAGE_TEST_HOST_SOURCE_DOWNLOAD") != "1" {
		return
	}
	plan, err = hostimage.Prepare(t.Context(), dir, plan, os.Stdout, roundTripper)
	if err != nil {
		t.Fatal(err)
	}
	data, _ = json.MarshalIndent(plan, "", "  ")
	if err = os.WriteFile(filepath.Join(dir, "plan.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
}
