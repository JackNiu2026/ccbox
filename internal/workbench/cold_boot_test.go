package workbench

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/host"
)

// Opt-in smoke test with the compiled CCBox backend and an isolated,
// networkless QEMU test machine. No local profile or guest image is needed.
func TestColdMigrationQEMUBoot(t *testing.T) {
	backend, qdir := os.Getenv("CCBOX_TEST_BACKEND"), os.Getenv("CCBOX_TEST_QEMU_DIR")
	if backend == "" || qdir == "" {
		t.Skip("set CCBOX_TEST_BACKEND and CCBOX_TEST_QEMU_DIR")
	}
	root, src, instance := makeColdProfile(t)
	dest, archive := filepath.Join(root, "new"), filepath.Join(root, "cold.ccbox")
	t.Setenv(cage.ConfigEnv, filepath.Join(src, "config.json"))
	exe := func(name string) string {
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		return filepath.Join(qdir, name)
	}
	run := func(code int, name string, args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, name, args...)
		host.HideCommandWindow(cmd)
		if name == backend {
			cmd.Stdin = strings.NewReader(string(migrationPass) + "\n")
		}
		out, err := cmd.CombinedOutput()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code {
			t.Fatalf("%s: %v %s", filepath.Base(name), err, out)
		}
		return string(out)
	}
	// BIOS boot sector prints a unique disk sentinel on QEMU's debug
	// console and exits through the debug-exit test device with code 33.
	message := "CCBOX-BOOT-" + filepath.Base(instance)
	boot := []byte{0xba, 0xe9, 0}
	for _, c := range []byte(message) {
		boot = append(boot, 0xb0, c, 0xee)
	}
	boot = append(boot, 0xba, 0xf4, 0, 0xb0, 16, 0xee, 0xf4)
	raw := make([]byte, 4<<20)
	copy(raw, boot)
	raw[510], raw[511] = 0x55, 0xaa
	image := filepath.Join(root, "input.raw")
	if err := os.WriteFile(image, raw, 0600); err != nil {
		t.Fatal(err)
	}
	disk := filepath.Join(instance, "disk")
	run(0, exe("qemu-img"), "convert", "-f", "raw", "-O", "qcow2", image, disk)
	start := func(path string) {
		t.Helper()
		run(0, exe("qemu-img"), "check", "-f", "qcow2", path)
		result := run(33, exe("qemu-system-x86_64"), "-accel", "tcg", "-m", "64", "-L", filepath.Join(qdir, "share"),
			"-net", "none", "-display", "none", "-serial", "none", "-monitor", "none", "-no-reboot",
			"-device", "isa-debug-exit,iobase=0xf4,iosize=0x04", "-debugcon", "stdio",
			"-drive", fmt.Sprintf("file=%s,if=ide,format=qcow2", strings.ReplaceAll(path, ",", ",,")))
		if !strings.Contains(result, message) {
			t.Fatalf("guest did not boot: %s", result)
		}
	}
	start(disk)
	before, err := os.ReadFile(disk)
	if err != nil {
		t.Fatal(err)
	}
	run(0, backend, "migrate", "export", archive, "--password-stdin")
	if err = os.Rename(src, filepath.Join(root, "offline")); err != nil {
		t.Fatal(err)
	}
	t.Setenv(cage.ConfigEnv, filepath.Join(dest, "config.json"))
	run(0, backend, "migrate", "verify", archive, "--password-stdin")
	run(0, backend, "migrate", "import", archive, dest, "--password-stdin")
	imported := filepath.Join(dest, "state", "lima", cage.InstanceName(dest, cage.EnvironmentDir(dest)), "disk")
	after, err := os.ReadFile(imported)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("disk differs before boot", err)
	}
	start(imported)
}
