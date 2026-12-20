package workbench

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/managedproxy"
)

func TestUnappliedSubscriptionRemainsDue(t *testing.T) {
	s := testServer(t)
	if err := writePrivate(s.configPath, cage.DefaultConfig()); err != nil {
		t.Fatal(err)
	}
	p, err := managedproxy.Load(s.profile)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.Import("test", "https://example.invalid/sub", []byte("proxies: [{name: x, type: socks5, server: safe.example, port: 1234}]"), "x", 1, ""); err != nil {
		t.Fatal(err)
	}
	p.Sources[1].Updated = time.Now().Add(-2 * time.Hour)
	p.Sources[1].Attempted = p.Sources[1].Updated
	if err = p.Save(s.profile); err != nil {
		t.Fatal(err)
	}
	s.refreshProxySubscriptions()
	for i := 0; i < 200 && s.busy(); i++ {
		time.Sleep(time.Millisecond * 10)
	}
	after, err := managedproxy.Load(s.profile)
	if err != nil {
		t.Fatal(err)
	}
	if after.Sources[1].Attempted.After(p.Sources[1].Attempted) || after.Sources[1].Error != "" {
		t.Fatal("premature subscription attempt")
	}
}

func TestStoppedGatePause(t *testing.T) {
	s := testServer(t)
	dir := s.instanceDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := writePrivate(filepath.Join(dir, "cage-gate.json"), map[string]string{"token": "1234567812345678123456781234567812345678123456781234567812345678", "run_id": "old", "socket": filepath.Join(t.TempDir(), "missing")}); err != nil {
		t.Fatal(err)
	}
	if err := s.pauseNetworkNow("paused"); err != nil {
		t.Errorf("stopped: %v", err)
	}
	if err := cage.DefaultConfig().RecordRunningAt(dir); err != nil {
		t.Fatal(err)
	}
	if err := s.pauseNetworkNow("paused"); err == nil {
		t.Fatal("live guest must acknowledge pause")
	}
}

func TestSubscriptionWaitsForLiveCore(t *testing.T) {
	s, _, started, finish := pendingProxyApply(t)
	before, err := managedproxy.Load(s.profile)
	if err != nil {
		t.Fatal(err)
	}
	checked := false
	proxyInterfaceCoreRunning = func(ctx context.Context, profile string, p managedproxy.Store) bool {
		_, bounded := ctx.Deadline()
		checked = bounded && profile == s.profile && p.Revision == before.Revision
		return false
	}
	s.refreshProxySubscriptions()
	if !checked || s.busy() {
		t.Fatal("unready core consumed an update job")
	}
	after, err := managedproxy.Load(s.profile)
	if err != nil || !after.Sources[0].Attempted.Equal(before.Sources[0].Attempted) {
		t.Fatal("unready core consumed retry window")
	}
	proxyInterfaceCoreRunning = func(context.Context, string, managedproxy.Store) bool { return true }
	s.refreshProxySubscriptions()
	awaitProxyStart(t, started)
	finish()
}
