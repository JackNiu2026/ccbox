package cli

import (
	"archive/tar"
	"context"
	"io"
	"os"
	"os/exec"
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

// Exercise the actual package selection in Bash without invoking sudo or APT.
func TestLitePackageTransactions(t *testing.T) {
	part := func(start, end string) string {
		_, tail, ok := strings.Cut(agentvm.SetupScript, start)
		body, _, found := strings.Cut(tail, end)
		if !ok || !found {
			t.Fatalf("missing script section %q", start)
		}
		return start + body
	}
	script := `set -euo pipefail
CLAUDE_CAGE=$1 ccbox_offline=$2 INSTALL_PYTHON=$3 CAGE_SETUP_PROGRESS=1
INSTALL_CODE_SERVER=0 INSTALL_GH=0
apt_get() { echo "APT $*"; }
` + part("\napt_get update\n", "\n# sshfs ") +
		part("\nif [[ \"$INSTALL_PYTHON\"", "\nif [[ \"$INSTALL_RUBY\"") +
		part("\n  if [[ \"${CLAUDE_CAGE:-}\" == 1 && \"$ccbox_offline\" == 0 ]]; then\n    # Only NodeSource", "\nfi\n\nif [[ \"$INSTALL_CHROMIUM\"")
	for _, tc := range []struct {
		mode     string
		installs int
	}{
		{"101", 1}, {"100", 1}, {"111", 3}, {"001", 2}, {"000", 1},
	} {
		out, err := exec.Command("bash", "-c", script, "fixture", tc.mode[:1], tc.mode[1:2], tc.mode[2:]).CombinedOutput()
		log := string(out)
		if err != nil || strings.Count(log, "APT install ") != tc.installs+1 || !strings.Contains(log, "APT install -y --no-install-recommends git ") ||
			strings.Contains(log, "python3-dev") != (tc.mode[2] == '1') ||
			strings.Contains(log, " python3") != (tc.mode[0] == '1' || tc.mode[2] == '1') ||
			strings.Contains(log, "CAGE_APT_BASE_PYTHON") != (tc.mode == "101") ||
			strings.Contains(log, "nodesource.list -o Dir::Etc::sourceparts=- -o APT::Get::List-Cleanup=0") != strings.HasPrefix(tc.mode, "10") {
			t.Errorf("cage/offline/python %s: %v\n%s", tc.mode, err, log)
		}
	}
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
