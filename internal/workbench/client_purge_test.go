package workbench

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestAIPurgeRequiresTicketAndCurrentArchive(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ticket := aiPurgeTicket{aiA, 8, randomToken(), ctx, time.Now().Add(time.Minute)}
	p := &aiProfile{ID: aiA, Archived: true}
	if !ticket.permits(p, 8, ticket.token, ctx) {
		t.Fatal("archived target denied")
	}
	if ticket.permits(p, 7, ticket.token, ctx) || ticket.permits(p, 8, "wrong", ctx) || ticket.permits(p, 8, ticket.token, t.Context()) || ticket.permits(&aiProfile{ID: aiB, Archived: true}, 8, ticket.token, ctx) {
		t.Fatal("unbound confirmation")
	}
	p.Archived = false
	if ticket.permits(p, 8, ticket.token, ctx) {
		t.Fatal("active profile accepted")
	}
	p.Archived = true
	ticket.until = time.Now().Add(-time.Second)
	if ticket.permits(p, 8, ticket.token, ctx) {
		t.Fatal("accepted expired ticket")
	}
	ticket.until = time.Now().Add(time.Second)
	cancel()
	if ticket.permits(p, 8, ticket.token, ctx) {
		t.Fatal("accepted revoked epoch")
	}
}

func TestAIPurgeScriptIsolation(t *testing.T) {
	py, err := exec.LookPath("python3")
	if runtime.GOOS == "windows" {
		py, err = exec.LookPath("python")
	}
	if err != nil {
		t.Skip("Python unavailable")
	}
	cmd := exec.Command(py, "-I", "-c", "import sys; compile(sys.stdin.read(), 'profile-cleanup', 'exec')")
	cmd.Stdin = strings.NewReader(aiPurgeScript)
	if data, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(data))
	}
	if runtime.GOOS != "linux" {
		return
	}
	home := t.TempDir()
	root := filepath.Join(home, ".local", "share", "ccbox", "ai", "codex")
	a, b := filepath.Join(root, aiA), filepath.Join(root, aiB)
	for _, dir := range []string{a, b} {
		if err = os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	run := func() error {
		cmd := exec.Command(py, "-I", "-", "codex", aiA, aiS, "-", "false")
		cmd.Env = []string{"HOME=" + home}
		cmd.Stdin = strings.NewReader(aiPurgeScript)
		return cmd.Run()
	}
	if run() == nil {
		t.Fatal("missing marker was accepted")
	}
	if err = os.WriteFile(filepath.Join(a, ".ccbox-profile"), []byte("codex:"+aiA+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(b, filepath.Join(a, "project")); err != nil {
		t.Fatal(err)
	}
	if err = run(); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(a); !os.IsNotExist(err) {
		t.Fatal("target still exists")
	}
	if _, err = os.Stat(b); err != nil {
		t.Fatal("sibling was touched", err)
	}
	if err = os.Symlink(b, a); err != nil {
		t.Fatal(err)
	}
	if run() == nil {
		t.Fatal("symlink target accepted")
	}
}
