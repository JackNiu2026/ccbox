package workbench

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Only run Bash from Git for Windows; never enter a user's WSL distribution.
func aiTestShell(t *testing.T) string {
	t.Helper()
	path, err := exec.LookPath("bash")
	if err != nil || runtime.GOOS == "windows" && !strings.Contains(strings.ToLower(strings.ReplaceAll(path, "/", `\`)), `\git\`) {
		t.Skip("native Bash not available")
	}
	return path
}

// Drive the actual guest planner, commit branch and APT hook without any
// network, SSH, package manager, sudo, or installed profile access.
func TestAIPlanWithMockedRepository(t *testing.T) {
	name := "python3"
	if runtime.GOOS == "windows" {
		name = "python"
	}
	py, err := exec.LookPath(name)
	if err != nil {
		t.Skip("Python 3 unavailable")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, py, "-I", "-B", "client_install_test.py", t.TempDir())
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
}

func TestAIViewerBoundLogin(t *testing.T) {
	s := testServer(t)
	first, second := s.trackAIViewer(aiS), s.trackAIViewer(aiS)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s.aiClients.login = &aiLogin{session: aiSession{aiS, aiA}, cancel: cancel}
	first()
	if ctx.Err() != nil {
		t.Fatal("still connected")
	}
	second()
	if ctx.Err() == nil || len(s.aiClients.viewers) != 0 {
		t.Fatal("last viewer did not revoke login")
	}
}
func TestAIClientOffSwitch(t *testing.T) {
	s := testServer(t)
	t.Setenv("CCBOX_DISABLE_AI_CLIENTS", "1")
	if w := aiRequest(s, "GET", "/api/ai-clients", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"supported":false`) {
		t.Fatal(w.Code, w.Body)
	}
	if w := aiRequest(s, "GET", "/api/ai-profiles", ""); w.Code != 404 {
		t.Fatal(w.Code, w.Body)
	}
}
