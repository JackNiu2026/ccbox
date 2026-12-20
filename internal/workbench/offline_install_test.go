package workbench

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sylvinus/agent-vm/internal/cage"
)

func TestOfflineClaudeRetry(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("guest requires Linux flock")
	}
	home := t.TempDir()
	dir := filepath.Join(home, ".config", "claude-cage")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, "claude-pending")
	create := func(path string) {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(result, want string, failure bool) {
		t.Helper()
		cmd := exec.Command("bash", "-c", "set -eu\nsleep(){ :; }\ncage_install_tool(){ echo \"$1\"; return "+result+"; }\n"+
			strings.ReplaceAll(pendingInstall, "/usr/local/share/ccbox/offline-v1", `"$HOME/offline-v1"`))
		cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin"}
		out, err := cmd.CombinedOutput()
		if (err != nil) != failure || string(out) != want {
			t.Fatalf("attempts %q, error %v", out, err)
		}
	}
	create(marker)
	run("1", "", false)
	create(filepath.Join(home, "offline-v1"))
	run("1", "claude\nclaude\nclaude\n", true)
	run("0", "claude\n", false)
	run("1", "", false)
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("completed installation still pending")
	}
}

func TestOfflineCLIArm(t *testing.T) {
	snapshot := []byte("data\nupdating")
	for _, pending := range []bool{false, true} {
		raw := bytes.Clone(snapshot)
		if pending {
			raw = append(raw, []byte("\nccbox-claude-pending")...)
		}
		got, armed := splitPendingCLI(raw)
		if armed != pending || !bytes.Equal(got, snapshot) {
			t.Fatalf("changed snapshot: %q", got)
		}
	}
}

func TestOfflineGuestProtocolUnchanged(t *testing.T) {
	// The offline bootstrap is not an upgrade to the installed guest protocol.
	old := cage.GuestManifest{Protocol: 1, Revision: "ceb8027396f595e159ad72f245fc5ba9e6b1017e97b6b819367dd29586d16baf", AppVersion: "1.3.0"}
	if !old.CanAttach() {
		t.Fatal("offline bootstrap must not force guest maintenance on existing profiles")
	}
}

func TestOfflineCLIDisabledWithoutGrant(t *testing.T) {
	s := testServer(t)
	s.ready = true
	s.pendingCLI = true
	s.publishGate(cage.GateStatus{RunID: "first", Mode: cage.GateClosed})
	if s.cliInstallRun != "" || !s.pendingCLI {
		t.Fatal("attempted install with network closed")
	}
	s.publishGate(cage.GateStatus{RunID: "first", Mode: cage.GateOpen})
	if s.cliInstallRun != "" || !s.pendingCLI {
		t.Fatal("attempted install without approved report")
	}
}
