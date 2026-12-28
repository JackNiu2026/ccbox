// SPDX-License-Identifier: Apache-2.0
package qemu

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestCCBoxFullGuest(t *testing.T) {
	dir := os.Getenv("CCBOX_FULL_GUEST_DIR")
	phase := os.Getenv("CCBOX_FULL_GUEST_PHASE")
	if dir == "" || phase == "" {
		t.Skip("requires disposable Debian test media")
	}
	root := os.Getenv("CCBOX_TEST_GPU_RUNTIME")
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
	defer cancel()
	path := func(s string) string { return filepath.Join(dir, s) }
	args := []string{"-machine", "q35,accel=whpx,kernel-irqchip=off", "-cpu", whpxQEMU64(),
		"-m", "4096", "-smp", "3", "-no-reboot", "-nodefaults", "-no-user-config",
		"-display", "none", "-vga", "none", "-monitor", "none", "-nic", "user,model=virtio-net-pci,restrict=on",
		"-serial", "file:" + path(phase+".boot"), "-serial", "file:" + path(phase+".log"),
		"-drive", "file=" + path(phase+".qcow2") + ",format=qcow2,if=virtio",
		"-drive", "file=" + path(phase+".iso") + ",if=virtio,readonly=on,format=raw"}
	if phase == "base" {
		args = append(args, "-drive", "file="+os.Getenv("CCBOX_TEST_PACKAGES")+",if=virtio,readonly=on,format=raw")
	}
	vnc := phase == "vnc"
	t.Setenv("CCBOX_GPU_DISPLAY", "")
	instance := t.TempDir()
	if vnc {
		if err := os.WriteFile(filepath.Join(instance, "ccbox-gpu-failed"), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	side, p := prepareDisplay(ctx, filepath.Join(root, "qemu-system-x86_64.exe"), args, instance)
	if p.enabled() == vnc {
		t.Fatal("unexpected GPU selection", p.renderer)
	}
	if vnc {
		p.args = append([]string{"-L", filepath.Join(root, "share")}, p.args...)
	}
	cmd := exec.CommandContext(ctx, side, p.args...)
	cmd.Dir = filepath.Dir(side)
	cmd.Env = append(cmd.Environ(), p.env...)
	cmd.SysProcAttr = &windows.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	data, err := os.ReadFile(path(phase + ".log"))
	if err != nil || !strings.Contains(string(data), "CCBOX_EXIT=0") {
		t.Fatalf("check guest log: %s", path(phase+".log"))
	}
}
