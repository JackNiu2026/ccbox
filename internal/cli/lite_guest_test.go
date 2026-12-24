package cli

import (
	"archive/tar"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agentvm "github.com/sylvinus/agent-vm"
	"github.com/sylvinus/agent-vm/internal/litemedia"
	"github.com/sylvinus/agent-vm/internal/state"
	"github.com/sylvinus/agent-vm/internal/vm"
)

type liteShell struct {
	vm.Backend
	calls, code int
	t           *testing.T
}

func (b *liteShell) Shell(ctx context.Context, name string, o vm.ShellOpts) (int, error) {
	b.calls++
	if name != building || len(o.Args) != 3 || o.Args[2] != litemedia.Receive {
		b.t.Fatal("wrong transfer destination")
	}
	archive := tar.NewReader(o.Stdin)
	header, err := archive.Next()
	if err != nil || header.Name != "git.deb" {
		b.t.Fatal(header, err)
	}
	data, err := io.ReadAll(archive)
	if err != nil || string(data) != "test" {
		b.t.Fatal(err)
	}
	return b.code, nil
}

func TestLiteGuestOnlyDuringNewBaseSetup(t *testing.T) {
	e := &app{state: state.Dir(t.TempDir())}
	b := &liteShell{t: t}
	seed := func() string { return e.seedLiteGuest(t.Context(), b, io.Discard) }
	if seed() != "" || b.calls != 0 {
		t.Fatal("empty cache changed setup")
	}
	dir := e.state.Path(filepath.Join("guest-media", "debian-13", litemedia.Directory))
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "git.deb"), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if seed() != litemedia.GuestHook() || b.calls != 1 {
		t.Fatal("cache not transferred")
	}
	b.code = 1
	if seed() != "" || b.calls != 2 {
		t.Fatal("failed transfer activated hook")
	}
	if err := os.WriteFile(e.state.Path(state.BaseVersion), []byte("retained"), 0600); err != nil {
		t.Fatal(err)
	}
	if seed() != "" || b.calls != 2 {
		t.Fatal("existing base touched")
	}
	start := strings.Index(agentvm.SetupScript, "\napt_get update\n")
	hook := strings.Index(agentvm.SetupScript, "\n  cage_seed_lite_packages\n")
	install := strings.Index(agentvm.SetupScript, "\napt_get install ")
	if start < 0 || hook <= start || install <= hook {
		t.Fatal("cache must be authenticated between APT update and install")
	}
}
