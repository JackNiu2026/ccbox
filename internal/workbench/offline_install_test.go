package workbench

import (
	"bytes"
	"github.com/sylvinus/agent-vm/internal/cage"
	"testing"
)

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
