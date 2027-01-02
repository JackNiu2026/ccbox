package workbench

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAIDiskReservationSurvivesInitialProfileRemoval(t *testing.T) {
	s := testServer(t)
	idx := aiIndex{Version: 1, Defaults: map[string]string{}, Profiles: []aiProfile{{ID: aiA, Label: "A", Provider: "codex", Fresh: true}}}
	if err := s.reserveAIDisk(&idx); err != nil {
		t.Fatal(err)
	}
	disk := idx.Disk
	saved, err := loadAIIndex(s.profile)
	if err != nil || !saved.Binding || saved.Disk != disk {
		t.Fatal(err, saved)
	}
	saved.Profiles = []aiProfile{{ID: aiB, Label: "B", Provider: "codex", Fresh: true}}
	if s.reserveAIDisk(&saved) != nil || saved.Disk != disk {
		t.Fatal("changed disk after lost reply")
	}
	archive := t.TempDir()
	for name, v := range map[string]any{aiProfileFile: saved, "manifest.json": map[string]bool{}} {
		if err := writePrivate(filepath.Join(archive, name), v); err != nil {
			t.Fatal(err)
		}
	}
	if checkArchiveContents(archive, deviceResetArchive{HasAIIndex: true}) == nil {
		t.Fatal("accepted index-only restore")
	}
}

func TestAIRevokeBeforeNextRenewal(t *testing.T) {
	s := testServer(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s.aiClients.login = &aiLogin{cancel: cancel}
	s.revokeAILogin()
	if ctx.Err() == nil || s.aiClients.loginGeneration == 0 {
		t.Fatal("stale login")
	}
}

func TestAIArchiveCollisionAndPurgeRestart(t *testing.T) {
	s := testServer(t)
	idx := aiIndex{Version: 1, Disk: aiA, Defaults: map[string]string{}, Profiles: []aiProfile{
		{ID: aiA, Provider: "codex", Label: "team", Archived: true, ArchivedAt: 1},
		{ID: aiB, Provider: "codex", Label: "team", Confirmed: true},
	}}
	act := func(id, action, label string) error {
		return idx.apply(id, aiMutation{Action: action, Label: label, Revision: &idx.Revision}, aiB)
	}
	if act(aiB, "unconfirm", "") != nil || idx.find(aiB).Confirmed {
		t.Fatal("manual signout failed")
	}
	if act(aiA, "rename", "archive") != nil || act(aiA, "restore", "") != nil || act(aiA, "archive", "") != nil {
		t.Fatal(idx)
	}
	if err := s.recordPurge(&idx, idx.find(aiA)); err != nil {
		t.Fatal(err)
	}
	tx := idx.find(aiA).PurgeID
	// Simulate disconnect before guest ack, and loss of the final host write.
	for i := 0; i < 2; i++ {
		saved, err := loadAIIndex(s.profile)
		if err != nil {
			t.Fatal(err)
		}
		idx = saved
		p := idx.find(aiA)
		if !p.Purging || p.PurgeID != tx || act(aiA, "restore", "") == nil || act(aiA, "rename", "x") == nil {
			t.Fatal("pending data became reusable")
		}
		if err = s.recordPurge(&idx, p); err != nil || p.PurgeID != tx {
			t.Fatal("changed transaction")
		}
		idx.Profiles = idx.Profiles[1:]
	}
	if idx.find(aiB) == nil {
		t.Fatal("sibling modified")
	}
}

func TestAIProfilePrepareMissingAndForeignDisk(t *testing.T) {
	shell := aiTestShell(t)
	root := t.TempDir()
	// The production script runs on Linux. BSD realpath lacks GNU -e.
	// Resolve an existing directory physically on both test hosts.
	const setup = `set -eu
HOME=$(pwd -P)
if [[ $4 == portable ]] || ! realpath -e "$HOME" >/dev/null 2>&1; then
    realpath() { test "$1" = -e && test -d "$2" && (cd -P -- "$2" && pwd -P); }
fi
provider=codex
profile=$1
fresh=$2
disk=$3
bind=$fresh
`
	run := func(fresh, disk, resolver string) error {
		cmd := exec.Command(shell, "--norc", "--noprofile", "-s", "--", aiA, fresh, disk, resolver)
		cmd.Dir = root
		cmd.Stdin = strings.NewReader(setup + aiPrepareScript)
		output, err := cmd.CombinedOutput()
		if err != nil && len(output) > 0 {
			t.Logf("prepare: %s", output)
		}
		return err
	}
	if err := run("true", aiB, "native"); err != nil {
		t.Fatal("initial binding", err)
	}
	if err := run("false", aiB, "portable"); err != nil {
		t.Fatal("reopen bound profile", err)
	}
	if run("false", aiS, "portable") == nil {
		t.Fatal("foreign disk accepted")
	}
	base := filepath.Join(root, ".local", "share", "ccbox", "ai", "codex", aiA)
	if err := os.Rename(base, base+".missing"); err != nil {
		t.Fatal(err)
	}
	if run("false", aiB, "native") == nil {
		t.Fatal("recreated initialized directory")
	}
	if _, err := os.Stat(base); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestAIProviderProbeIsolatesForeignUnit(t *testing.T) {
	shell := aiTestShell(t)
	script := strings.Replace(aiStatusScript, ". /etc/os-release", "ID=debian; VERSION_ID=13", 1)
	cmd := exec.Command(shell, "--noprofile", "--norc", "-s")
	cmd.Stdin = strings.NewReader(`
dpkg(){ echo amd64; }
dpkg-query(){ return 1; }
systemctl(){
 case "$*" in
 *codex*Description*) echo "Foreign unit description";;
 *codex*) echo active;;
 *) echo inactive;;
 esac
}
` + script)
	b, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatal(err, string(b))
	}
	states, err := parseAIStatus(string(b))
	if err != nil || !states["codex"].Unavailable || states["antigravity"].Unavailable {
		t.Fatal(err, string(b))
	}
}

func TestAIProviderIsolationAndFailClosed(t *testing.T) {
	var a aiClientState
	lock := a.displayLock("codex")
	lock.Lock()
	defer lock.Unlock()
	other := a.displayLock("antigravity")
	if grok := a.displayLock("grok"); grok == lock || grok == other {
		t.Fatal("Grok must use a separate display lock")
	}
	if !other.TryRLock() {
		t.Fatal("blocked unrelated platform")
	}
	other.RUnlock()
	parsed, err := parseAIStatus("codex - unavailable -\nantigravity 1.0 pending -\ngrok - none -")
	if err != nil || !parsed["codex"].Unavailable || !parsed["antigravity"].Pending {
		t.Fatal(parsed, err)
	}
	idx := aiIndex{Profiles: []aiProfile{{ID: aiA, Provider: "antigravity"}}}
	if _, err = (aiOpenRequest{ProfileID: aiA}).decide(parsed["antigravity"], idx); err == nil {
		t.Fatal("pending treated as managed")
	}
	if strings.Contains(aiStatusScript, ".pending") || !strings.Contains(aiPrerequisites("codex"), "/usr/bin/chromium") || !strings.Contains(aiSessionScript, "$XDG_RUNTIME_DIR/ibus") {
		t.Fatal("missing runtime guards")
	}
	for _, path := range []string{"/api/ai-sessions/" + aiA + "/vnc", "/api/ai-profiles", "/api/%61i-clients"} {
		var problem *AgentError
		err := AgentSocket(t.Context(), "", AgentTarget{}, path, nil, nil)
		if !errors.As(err, &problem) || problem.Code != "native_transport_required" {
			t.Fatal(path, err)
		}
	}
}

func TestAIViewerRequiresSuccessfulHandshake(t *testing.T) {
	for _, result := range []byte{1, 0} {
		data := append([]byte("RFB 003.008\n\x01\x02"), make([]byte, 20)...)
		data[len(data)-1] = result
		viewers := 0
		watch := &aiViewerReader{Reader: bytes.NewReader(data), connected: func() func() { viewers++; return func() { viewers-- } }}
		for range len(data) - 1 {
			_, _ = watch.Read(make([]byte, 1))
		}
		if viewers != 0 {
			t.Fatal("premature viewer")
		}
		_, _ = io.Copy(io.Discard, watch)
		if viewers != 1-int(result) {
			t.Fatal("invalid viewer count")
		}
		if watch.release != nil {
			watch.release()
		}
		if viewers != 0 {
			t.Fatal("viewer leak")
		}
	}
}

func TestAIStoredTerminalResult(t *testing.T) {
	m := jobManager{state: Job{ID: aiA, Running: true, Kind: "ai-client-stop"}}
	m.finishLocked(&jobExecution{id: aiA, ctx: context.Background()}, context.Canceled)
	m.state = Job{ID: aiB}
	if j, ok := m.aiResult(aiA); !ok || !j.Canceled || j.Running {
		t.Fatal(j)
	}
}

func TestAIExpiredPurgeDuringProbe(t *testing.T) {
	ticket := aiPurgeTicket{aiA, 2, randomToken(), t.Context(), time.Now().Add(-time.Second)}
	if ticket.permits(&aiProfile{ID: aiA, Archived: true}, 2, ticket.token, t.Context()) {
		t.Fatal("expired")
	}
}
