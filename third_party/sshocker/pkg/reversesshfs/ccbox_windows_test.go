package reversesshfs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCCBoxHostGitSeesUnchangedLink(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	root := t.TempDir()
	c, _, _ := serveRooted(t, root, false)
	target := "../src/路径 with spaces"
	file := filepath.Join(root, "entry")
	if err := c.Symlink(target, file); err != nil {
		t.Fatal(err)
	}
	git := func(input string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Stdin = strings.NewReader(input)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%q %v", args, err)
		}
		return strings.TrimSpace(string(out))
	}
	git("", "init", "-q")
	git("", "config", "core.symlinks", "false")
	id := git(target, "hash-object", "-w", "--stdin")
	git("", "update-index", "--add", "--cacheinfo", "120000,"+id+",entry")
	git("", "update-index", "--refresh")
	git("", "diff-files", "--quiet", "--", "entry")
	// A backup tool that drops metadata should leave a regular file only.
	copyPath := filepath.Join(root, "plain")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copyPath, data, 0600); err != nil {
		t.Fatal(err)
	}
	if info, err := c.Lstat(copyPath); err != nil || !info.Mode().IsRegular() {
		t.Fatal(info, err)
	}
	if _, err := c.ReadLink(copyPath); err == nil {
		t.Fatal("link inferred from ordinary content")
	}
}

func TestCCBoxSharedDevelopmentTree(t *testing.T) {
	root := t.TempDir()
	client, _, _ := serveRooted(t, root, false)
	file := filepath.Join(root, "runner")
	link := filepath.Join(root, "runner-link")
	if err := os.WriteFile(file, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := client.Chmod(file, 0751); err != nil {
		t.Fatal(err)
	}
	if err := client.Symlink("runner", link); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(link); err != nil || !fi.Mode().IsRegular() {
		t.Fatal("unexpected host link", fi, err)
	}
	ro, _, _ := serveRooted(t, root, true)
	if target, err := ro.ReadLink(link); err != nil || target != "runner" {
		t.Fatal(target, err)
	}
	if fi, err := ro.Lstat(file); err != nil || fi.Mode()&0111 != 0111 {
		t.Fatal(fi, err)
	}
	if err := ro.Chmod(file, 0600); err == nil {
		t.Fatal("read-only mount changed permissions")
	}
	if err := ro.Symlink("runner", filepath.Join(root, "blocked")); err == nil {
		t.Fatal("read-only mount created link")
	}
	if err := client.Symlink("runner", filepath.Join(root, ".git")); err == nil {
		t.Fatal("protected git metadata overwritten")
	}
	if _, err := os.Lstat(filepath.Join(root, ".git")); !os.IsNotExist(err) {
		t.Fatal("unexpected metadata", err)
	}
}
