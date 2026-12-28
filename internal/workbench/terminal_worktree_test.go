package workbench

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorktreeGuestRegistration(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 unavailable")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	cmd := exec.CommandContext(t.Context(), python, "-B", "-m", "unittest", "cli_worktree_test")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("worktree registration %v %s", err, b)
	}
}

func TestWorktreeNamesAndAdmission(t *testing.T) {
	for _, bad := range []string{"..", "-new", "repo/escape", "origin\\path", "a b", "a;ls", "123", "con", "cOm1", "LPT9", "AUX", "nul", "prn", strings.Repeat("a", 65)} {
		if validWorktreeName(bad) {
			t.Errorf("invalid worktree name %q", bad)
		}
	}
	for _, good := range []string{"A", "fix-41", "2task_7", strings.Repeat("x", 64)} {
		if !validWorktreeName(good) {
			t.Errorf("rejected %q", good)
		}
	}
	name := ""
	req := terminalRequest{Kind: "claude", Worktree: &name}
	if err := req.normalizeWorktree("claude"); err != nil || !validWorktreeName(*req.Worktree) {
		t.Fatal(err)
	}
	if err := req.normalizeWorktree("ccs team"); err == nil {
		t.Fatal("wrapper allowed")
	}
	req.sharedID = "existing"
	if req.normalizeWorktree("claude") == nil {
		t.Fatal("reopen changed tree")
	}
	req.sharedID = ""
	req.Kind = "shell"
	if req.normalizeWorktree("claude") == nil {
		t.Fatal("shell accepted")
	}
	var tm terminalManager
	tm.sessions = map[string]*terminalSession{"one": {workspace: "repo", worktree: "Fix-2"}}
	if !tm.usesWorktree("repo", "fix-2") || tm.usesWorktree("other", "fix-2") {
		t.Fatal("active name conflict")
	}
	tm.sessions["one"].conversationEnded = true
	if tm.usesWorktree("repo", "fix-2") {
		t.Fatal("a shell left after the CLI ended must not block reopen")
	}
	tm.sessions["one"].closed = true
	if tm.usesWorktree("repo", "fix-2") {
		t.Fatal("closed terminal blocks resume")
	}
}

func TestWorktreeGitGuard(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	root := t.TempDir()
	if err := exec.Command("git", "-C", root, "init", "-q").Run(); err != nil {
		t.Fatal(err)
	}
	if err := checkTreeGit(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("git", "-C", root, "config", "core.hooksPath", "hooks").Run(); err != nil {
		t.Fatal(err)
	}
	if err := checkTreeGit(t.Context(), root); err == nil {
		t.Fatal("unprotected hooks accepted")
	}
}

func TestWorktreeRecordRoundTrip(t *testing.T) {
	s := testServer(t)
	root := t.TempDir()
	s.preferences.Workspace = root
	if err := writePrivate(filepath.Join(s.profile, "environment.json"), map[string]string{"directory": root}); err != nil {
		t.Fatal(err)
	}
	script, r, err := s.prepareConversationInTree(root, claudeSelection{}, "", nil, "Fix-1", false)
	if err != nil {
		t.Fatal(err)
	}
	tree := strings.TrimRight(s.cliWorkspace(root), "/") + "/.claude/worktrees/Fix-1"
	if r.GuestWorkspace != tree || r.Worktree != "Fix-1" || !strings.Contains(script, `"new_worktree":true`) {
		t.Fatal("missing first launch binding", r.GuestWorkspace)
	}
	r.Resume = true
	r.GuestWorkspace = tree + "/src"
	save := func() {
		if err := writePrivate(mobileRecordPath(s.profile, r.ID), r); err != nil {
			t.Fatal(err)
		}
	}
	save()
	script, again, err := s.prepareTerminalConversation(root, claudeSelection{}, r.ID, nil)
	if err != nil || again.GuestWorkspace != tree+"/src" || strings.Contains(script, "new_worktree") || !strings.Contains(script, tree+"/src") {
		t.Fatal("lost workspace on reopen", err)
	}
	for _, invalid := range []string{"", s.cliWorkspace(root), tree + "2", tree + "/../bad", tree + "/a/../../outside"} {
		r.GuestWorkspace = invalid
		save()
		if _, _, err = s.prepareTerminalConversation(root, claudeSelection{}, r.ID, nil); err == nil {
			t.Errorf("reopened %q", invalid)
		}
	}
	if _, err = os.Stat(mobileRecordPath(s.profile, r.ID)); err != nil {
		t.Fatal("lost history")
	}
}

func TestWorktreeDiscoveryRejectsOtherTree(t *testing.T) {
	root := "/project"
	for _, bad := range []string{root, root + "/.claude/worktrees/10", root + "/.claude/worktrees/a/../b", root + "-2/.claude/worktrees/a"} {
		if discoveredWorktree(root, bad) != "" {
			t.Errorf("claimed %q", bad)
		}
	}
	if discoveredWorktree(root, root+"/.claude/worktrees/task-2/src") != "task-2" {
		t.Fatal("lost nested cwd")
	}
}
