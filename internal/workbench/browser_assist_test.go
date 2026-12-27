package workbench

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBrowserAssistBoundaries(t *testing.T) {
	s := &Server{}
	w := httptest.NewRecorder()
	s.browserAssist(w, httptest.NewRequest("POST", "/api/browser/assist", strings.NewReader("{}")))
	if w.Code != 403 {
		t.Fatal("untrusted client admitted")
	}
	if s.phoneSurfaceNetwork(context.Background()) {
		t.Fatal("stopped environment must fail closed")
	}
	target := assistTarget{ID: "a", Document: "d", URL: "https://example.org/"}
	if !target.valid() {
		t.Fatal("expected ordinary document")
	}
	for _, url := range []string{"file:///tmp", "chrome://settings", "http://localhost:18080/", "https://127.0.0.1/", "https://a:b@example.org/", "https://claude.ai/"} {
		target.URL = url
		if target.valid() {
			t.Fatalf("unsafe target: %s", url)
		}
	}
}
func TestBrowserAssistApprovals(t *testing.T) {
	task := assistTask{Request: "85aacb88-7850-4516-8eea-01ad333b15e3", Op: "click", Ref: "1-fad"}
	if !task.valid() || task.passive() {
		t.Fatal("click needs approval")
	}
	digest := task.fingerprint()
	task.Ref = "2-ffe"
	if task.fingerprint() == digest {
		t.Fatal("changed selection reused approval")
	}
	for _, op := range []string{"cookies", "eval", "paste", "editor", "upload", "preview", "navigate", "file-read"} {
		task.Op = op
		if task.valid() {
			t.Fatalf("unexpected operation %s", op)
		}
	}
	task.Op = "snapshot"
	task.Ref = ""
	if !task.valid() || !task.passive() {
		t.Fatal("authorized snapshot")
	}
	task.Data = "secret"
	if task.valid() {
		t.Fatal("unexpected file content")
	}
}
func TestBrowserAssistLegacyPollStaysWithOriginalGrant(t *testing.T) {
	// A running helper can predate cancellation support. It only advertises
	// one request at a time, and repeats it until claim, timeout or cancel.
	terminal := newTerminalSession(nil)
	a := &assistGrant{terminal: terminal}
	b := &assistGrant{terminal: terminal}
	id := "ffc3f3f1-cc44-4636-aa71-dcc62024b08b"
	if !a.bindRequest(id) || !a.bindRequest(id) {
		t.Fatal("a repeated poll on the original tab should work")
	}
	if b.bindRequest(id) || b.outstanding != "" {
		t.Fatal("new grant inherited the previous tab's pending task")
	}
	a.outstanding = ""
	if a.bindRequest(id) {
		t.Fatal("completed task was accepted twice")
	}
	if !b.bindRequest("3851f86a-b773-4e15-b34b-f10347e8cff5") {
		t.Fatal("new grant blocked a new task")
	}
}

func TestBrowserAssistOptIn(t *testing.T) {
	var in terminalRequest
	if json.Unmarshal([]byte(`{"kind":"claude"}`), &in) != nil || in.BrowserAssist {
		t.Fatal("enabled by default")
	}
	term := newTerminalSession(nil)
	term.kind = "claude"
	term.connectionID = "id"
	term.assistCLI = "session"
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	lease := &assistGrant{ctx: ctx, terminal: term}
	if !lease.alive() {
		t.Fatal("new terminal unavailable")
	}
	s := &Server{}
	if s.assistNetwork(context.Background(), lease) {
		t.Fatal("grant survived a stopped guest")
	}
	term.conversationEnded = true
	if lease.alive() {
		t.Fatal("terminal ended")
	}
	term.conversationEnded = false
	cancel()
	if lease.alive() {
		t.Fatal("revoked grant")
	}
}

func TestBrowserAssistGateEpoch(t *testing.T) {
	s, _, gate := windowsPhoneDesktopFixture(t)
	status := gate.Status()
	s.publishGate(status)
	lease := &assistGrant{ctx: t.Context(), runID: status.RunID, terminal: newTerminalSession(nil)}
	if !s.assistNetwork(t.Context(), lease) {
		t.Fatal("a verified local environment should be available")
	}
	s.mu.Lock()
	s.safety.pauseVersion++
	s.mu.Unlock()
	if s.assistNetwork(t.Context(), lease) {
		t.Fatal("old grant survived network pause and recovery")
	}
	lease.pauseVersion++
	lease.runID = "other"
	if s.assistNetwork(t.Context(), lease) {
		t.Fatal("old grant survived a guest restart")
	}
}

func TestBrowserAssistRespectsSharedFolderChanges(t *testing.T) {
	s := testServer(t)
	dir, ordinary := shareTestDir(t, s), shareTestDir(t, s)
	s.preferences.Workspace = dir
	check := func(upload, save bool) {
		t.Helper()
		if s.assistFileAllowed(dir, "upload") != upload || s.assistFileAllowed(dir, "save") != save {
			t.Fatalf("unexpected assist access, want upload=%t save=%t", upload, save)
		}
	}
	check(true, true)
	changeGrant(t, s, fileChange{Action: "add", Path: ordinary, Mode: shareWrite})
	if s.assistFileAllowed(ordinary, "save") || s.assistFileAllowed(ordinary, "upload") {
		t.Fatal("standalone folder treated as terminal project")
	}
	changeGrant(t, s, fileChange{Action: "mode", Path: dir, Mode: shareRead})
	check(true, false)
	result, failed := s.assistSaveResult(dir, assistResult{Text: "sensitive page content"})
	if !failed || strings.Contains(result.Text, "sensitive") {
		t.Fatal("save completed after share write permission revoked")
	}
	changeGrant(t, s, fileChange{Action: "pause"})
	check(false, false)
	changeGrant(t, s, fileChange{Action: "resume"})
	check(true, false)
	changeGrant(t, s, fileChange{Action: "mode", Path: dir, Mode: shareOff})
	check(false, false)
}
