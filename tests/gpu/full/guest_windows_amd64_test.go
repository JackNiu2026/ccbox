//go:build e2e

// End-to-end acceptance on a Windows WHPX host with a real GPU. All writes
// are to disposable overlays. No user image, host shares or forwarded ports.
package full

import (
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

	"github.com/lima-vm/lima/v2/pkg/iso9660util"
	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/guestprofile"
)

func TestDebianChromium(t *testing.T) {
	root := os.Getenv("CCBOX_TEST_GPU_RUNTIME")
	if root == "" {
		t.Skip("requires CCBox Windows GPU build and offline test media")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) string { t.Helper(); b, err := os.ReadFile(name); must(err); return string(b) }
	pin := func(name, pattern string) string {
		m := regexp.MustCompile(pattern).FindStringSubmatch(read(name))
		if len(m) != 2 {
			t.Fatal("missing pin", name)
		}
		return m[1]
	}
	verify := func(env string, h hash.Hash, want string) string {
		t.Helper()
		name := os.Getenv(env)
		if !filepath.IsAbs(name) || strings.Contains(name, ",") {
			t.Fatal("expected absolute path in", env)
		}
		f, err := os.Open(name)
		must(err)
		defer f.Close()
		_, err = io.Copy(h, f)
		must(err)
		if !strings.EqualFold(fmt.Sprintf("%x", h.Sum(nil)), want) {
			t.Fatal("digest mismatch", env)
		}
		return name
	}
	debian := verify("CCBOX_QA_DEBIAN", sha512.New(), pin("../../../third_party/lima/templates/_images/debian-13.yaml", `debian-13-genericcloud-amd64-[^"]+\.qcow2"\s+arch: "x86_64"\s+digest: "sha512:([a-f0-9]{128})"`))
	editor := verify("CCBOX_QA_EDITOR", sha256.New(), pin("../../../internal/cage/tool-versions.env", `(?m)^CAGE_CODE_SERVER_AMD64_SHA256=([a-f0-9]{64})$`))
	verify("CCBOX_TEST_PACKAGES", sha256.New(), os.Getenv("CCBOX_TEST_PACKAGES_SHA256"))
	dir := t.TempDir()
	if strings.Contains(dir, ",") || !filepath.IsAbs(root) {
		t.Fatal("invalid test path")
	}
	t.Setenv("CCBOX_FULL_GUEST_DIR", dir)
	// Test the private display selector against the same module graph as
	// cmd/cage. Build only the display files; leave the vendored tree intact.
	helper := filepath.Join(dir, "driver.test.exe")
	args := []string{"test", "-c", "-o", helper}
	for _, src := range []string{
		"../../../third_party/lima/pkg/driver/qemu/cpu_windows_amd64.go",
		"../../../third_party/lima/pkg/driver/qemu/ccbox_adapter_windows.go",
		"../../../third_party/lima/pkg/driver/qemu/ccbox_display.go",
		"../../../third_party/lima/pkg/driver/qemu/ccbox_probe_windows.go",
		"testdata/ccbox_full_windows_amd64_test.go",
	} {
		dst := filepath.Join(dir, filepath.Base(src))
		must(os.WriteFile(dst, []byte(read(src)), 0600))
		args = append(args, dst)
	}
	compile := exec.CommandContext(t.Context(), "go", args...)
	if out, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}

	cfg := cage.DefaultConfig()
	p, err := guestprofile.New(guestprofile.Options{})
	must(err)
	cfg.GuestProfile = p
	profile := fmt.Sprintf("work=%s\nbrowser=%s\nworkhome=%s\nbhome=%s\n", p.Username, p.BrowserUsername, p.WorkHomePath(), p.BrowserHomePath())
	entry := func(name, body string) iso9660util.Entry {
		return iso9660util.Entry{Path: name, Reader: strings.NewReader(body)}
	}
	disk := func(name string) string { return filepath.Join(dir, name+".qcow2") }
	for _, step := range []struct{ phase, backing, action, expected string }{
		{"base", debian, "setup", ""},
		{"gpu", disk("base"), "start", "gpu"},
		{"resume", disk("gpu"), "resume", "gpu"},
		{"noseat", disk("base"), "start", "vnc"},
		{"vnc", disk("gpu"), "resume", "vnc"},
	} {
		phase := step.phase
		t.Log("boot", phase)
		create := exec.Command(filepath.Join(root, "qemu-img.exe"), "create", "-f", "qcow2", "-F", "qcow2", "-b", step.backing, disk(phase), "14G")
		if out, err := create.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		entries := []iso9660util.Entry{
			entry("meta-data", "instance-id: ccbox-qa-full\nlocal-hostname: ccbox-qa\n"),
			entry("user-data", read("boot.sh")), entry("profile", profile),
		}
		marker := "CCBOX_BASE_READY"
		if phase == "base" {
			f, err := os.Open(editor)
			must(err)
			defer f.Close()
			entries = append(entries, entry("test.sh", read("base.sh")), entry("setup", cfg.SetupScript()), iso9660util.Entry{Path: "editor.deb", Reader: f})
		} else {
			marker = "CCBOX_FULL_OK " + step.action + " " + step.expected
			mode := fmt.Sprintf("phase=%s\naction=%s\nexpected=%s\n", phase, step.action, step.expected)
			entries = append(entries, entry("test.sh", read("session.sh")), entry("mode", mode), entry("start", cfg.StartScript()), entry("resume", cfg.ResumeScript()), entry("chromium.py", read("../chromium.py")), entry("check.py", read("../check.py")))
		}
		must(iso9660util.Write(filepath.Join(dir, phase+".iso"), "cidata", entries))
		t.Setenv("CCBOX_FULL_GUEST_PHASE", phase)
		cmd := exec.CommandContext(t.Context(), helper, "-test.run", "^TestCCBoxFullGuest$", "-test.v")
		out, err := cmd.CombinedOutput()
		t.Logf("%s", out)
		log := read(filepath.Join(dir, phase+".log"))
		for _, line := range strings.Split(log, "\n") {
			if strings.HasPrefix(line, "CCBOX_") || strings.Contains(line, "OpenGL renderer string:") {
				t.Log(line)
			}
		}
		if err != nil || !strings.Contains(log, marker) {
			t.Fatalf("%s failed %v: %s", phase, err, log[max(0, len(log)-2200):])
		}
	}
}
