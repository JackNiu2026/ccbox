//go:build e2e

package cage

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"fmt"
	"hash"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/lima-vm/lima/v2/pkg/iso9660util"
	"github.com/sylvinus/agent-vm/internal/diagnostics"
)

// TestDebianRuntimeE2E exercises the actual Debian package manager and
// systemd with no shared folders, host port forwards or external network.
// The input image is always read through a disposable QEMU snapshot.
func TestDebianRuntimeE2E(t *testing.T) {
	root := os.Getenv("CCBOX_QA_QEMU")
	if root == "" {
		t.Skip("set CCBOX_QA_QEMU, CCBOX_QA_DEBIAN and CCBOX_QA_EDITOR to run offline Debian QA")
	}
	binary := filepath.Join(root, "qemu-system-x86_64")
	image, editor := os.Getenv("CCBOX_QA_DEBIAN"), os.Getenv("CCBOX_QA_EDITOR")
	for _, path := range []string{root, image, editor} {
		if !filepath.IsAbs(path) || strings.Contains(path, ",") {
			t.Fatal("QA paths must be absolute and contain no commas")
		}
	}
	read := func(path string) string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	checked := func(path string, h hash.Hash, source, pattern string) *os.File {
		t.Helper()
		match := regexp.MustCompile(pattern).FindStringSubmatch(source)
		if len(match) != 2 {
			t.Fatal("missing locked digest for", path)
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		if _, err = io.Copy(h, f); err != nil {
			t.Fatal(err)
		}
		if fmt.Sprintf("%x", h.Sum(nil)) != match[1] {
			t.Fatal("unexpected digest for", path)
		}
		if _, err = f.Seek(0, 0); err != nil {
			t.Fatal(err)
		}
		return f
	}
	checked(image, sha512.New(), read("../../third_party/lima/templates/_images/debian-13.yaml"), `debian-13-genericcloud-amd64-[^"]+\.qcow2"\s+arch: "x86_64"\s+digest: "sha512:([a-f0-9]{128})"`)
	deb := checked(editor, sha256.New(), toolVersions, `(?m)^CAGE_CODE_SERVER_AMD64_SHA256=([a-f0-9]{64})\r?$`)
	dir := t.TempDir()
	// The ISO writer and QEMU allocate their own temporary workspaces.
	for _, k := range []string{"TEMP", "TMP", "TMPDIR"} {
		t.Setenv(k, dir)
	}
	section := func(script, start, end string) string {
		t.Helper()
		_, tail, ok := strings.Cut(script, start)
		body, _, done := strings.Cut(tail, end)
		if !ok || !done {
			t.Fatalf("missing guest section %q", start)
		}
		return start + body
	}
	text := func(path, value string) iso9660util.Entry {
		return iso9660util.Entry{Path: path, Reader: strings.NewReader(value)}
	}
	entries := []iso9660util.Entry{
		text("meta-data", "instance-id: ccbox-runtime-qa\nlocal-hostname: ccbox-qa\n"),
		text("user-data", read("testdata/debian-runtime.sh")),
		text("log-run", diagnostics.GuestRunner()),
		text("display.py", read("../../scripts/gpu-display/display.py")),
		text("display_test.py", read("../../scripts/gpu-display/display_test.py")),
		text("guest-wait-services.py", guestWaitServices),
		text("guest-units.sh", guestUnits),
		text("apt-wait.sh", packageWait),
		text("recover.sh", packageWait+"\n"+section(aptBootstrap, "#!/bin/sh", "version=$(dpkg-query")),
		text("editor.sh", section(guestServices, "sudo tee /usr/local/bin/cage-editor-start", "printf 'cage-browser ALL=")),
		text("credentials.sh", section(guestStart, `mkdir -p "$HOME/.config/claude-cage"`, "sudo install -d -o cage-browser")),
		{Path: "editor.deb", Reader: deb},
	}
	for _, pkg := range []string{"cage", "workbench"} {
		name := pkg + ".test"
		path := filepath.Join(dir, name)
		cmd := exec.CommandContext(t.Context(), "go", "test", "-c", "-ldflags=-s -w", "-o", path, "../"+pkg)
		cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		entries = append(entries, iso9660util.Entry{Path: name, Reader: f})
	}
	seed := filepath.Join(dir, "seed.iso")
	if err := iso9660util.Write(seed, "cidata", entries); err != nil {
		t.Fatal(err)
	}
	serial := filepath.Join(dir, "qa.log")
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "-L", filepath.Join(root, "share"), "-machine", "pc", "-accel", "tcg,thread=multi", "-cpu", "max", "-m", "1536", "-smp", "2", "-display", "none", "-monitor", "none", "-no-reboot",
		"-nic", "user,model=virtio-net-pci,restrict=on", "-serial", "null", "-serial", "file:"+serial,
		"-drive", "file="+image+",if=virtio,format=qcow2,snapshot=on",
		"-drive", "file="+seed+",if=virtio,format=raw,readonly=on")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Errorf("QEMU: %v %s", err, out)
	}
	log := strings.ReplaceAll(read(serial), "\r", "")
	t.Log(log)
	for _, marker := range []string{"CCBOX_QA_EXIT=0", "CAGE_APT_WAIT 0", "CAGE_APT_RESUME", "CCBOX_QA_DPKG_RECOVERED", "CCBOX_QA_EDITOR_LAZY", "CCBOX_QA_EDITOR_FIRST_OK", "CCBOX_QA_EDITOR_RESTART_OK"} {
		if !strings.Contains(log, "\n"+marker+"\n") {
			t.Errorf("missing %s", marker)
		}
	}
	if strings.Count(log, "\n--- PASS: Test") != 9 || strings.Contains(log, "--- SKIP:") {
		t.Error("expected all nine top-level Linux tests to pass")
	}
}
