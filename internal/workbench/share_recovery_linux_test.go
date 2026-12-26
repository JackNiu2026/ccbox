package workbench

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Run as an unprivileged guest user on a disposable Linux runner with
// /dev/fuse, allow_other and non-interactive sudo for the read-only guard.
func TestShareRecoveryLinuxTransport(t *testing.T) {
	if os.Getenv("CCBOX_DISPOSABLE_SHARE_TEST") != "1" {
		t.Skip("requires a disposable Linux guest")
	}
	if os.Getuid() == 0 {
		t.Fatal("run as the ordinary guest account")
	}
	root := t.TempDir()
	target := filepath.Join(t.TempDir(), "guest mount")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	src, dst := filepath.Join(root, "probe"), filepath.Join(target, "probe")
	if err := os.WriteFile(src, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	script := shareRepairScript(target, root)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	start := func() *projectShare {
		cmd := exec.CommandContext(ctx, "/bin/sh", "-c", script)
		cmd.Stderr = os.Stderr
		share, err := startProjectTransport(cmd, root, false)
		if err != nil {
			t.Fatal(err)
		}
		return share
	}
	reject := func() {
		p := start()
		defer p.close()
		select {
		case <-p.done:
		case <-ctx.Done():
			t.Fatal("unexpected mount")
		}
	}
	if err := os.WriteFile(dst, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	reject()
	if b, e := os.ReadFile(dst); e != nil || string(b) != "keep" {
		t.Fatal("leftover lost", e)
	}
	if err := os.Remove(dst); err != nil {
		t.Fatal(err)
	}
	held, err := os.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	reject()
	held.Close()
	for _, value := range []string{"original", "after-reconnect"} {
		func() {
			p := start()
			defer p.close()
			for {
				if b, e := os.ReadFile(dst); e == nil && string(b) == value {
					break
				}
				select {
				case <-p.done:
					t.Fatal("transport died")
				case <-ctx.Done():
					t.Fatal("mount timed out")
				case <-time.After(100 * time.Millisecond):
				}
			}
			defer func() {
				if out, e := exec.Command("fusermount3", "-u", target).CombinedOutput(); e != nil {
					t.Error(e, string(out))
				}
			}()
			reject()
			if err := os.WriteFile(dst, []byte("after-reconnect"), 0600); err != nil {
				t.Fatal(err)
			}
			if b, e := os.ReadFile(src); e != nil || string(b) != "after-reconnect" {
				t.Fatal("no round trip", e)
			}
		}()
	}
}
