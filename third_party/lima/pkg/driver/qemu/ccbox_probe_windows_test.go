// SPDX-License-Identifier: Apache-2.0
package qemu

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCCBoxProbeRequiresPausedMachine(t *testing.T) {
	if qmpReady([]byte("{\"QMP\":{}}\n")) || qmpReady([]byte("{\"id\":2,\"return\":{\"running\":true}}")) {
		t.Fatal("false ready")
	}
	if !qmpReady([]byte("{\"id\":2,\"return\":{\"running\":false,\"status\":\"prelaunch\"}}\r\n")) {
		t.Fatal("missing prelaunch")
	}
	if _, ok := displayRuntime(filepath.Join(t.TempDir(), "qemu-system-x86_64.exe")); ok {
		t.Fatal("unbundled executable")
	}
}
func TestCCBoxDisplayManifest(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "ccbox-gpu")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	data := []byte("test image")
	hashes := map[string]string{}
	for _, name := range []string{"qemu-system-x86_64.exe", "opengl32.dll", "libgallium_wgl.dll", "libEGL.dll", "libGLESv2.dll", "dxil.dll", "SDL2.DLL"} {
		hashes[name] = fmt.Sprintf("%x", sha256.Sum256(data))
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write := func() {
		m, err := json.Marshal(hashes)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "display.json"), m, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write()
	exe := filepath.Join(root, "qemu-system-x86_64.exe")
	if _, ok := displayRuntime(exe); !ok {
		t.Fatal("Windows DLL case mismatch")
	}
	hashes["sdl2.dll"] = hashes["SDL2.DLL"]
	write()
	if _, ok := displayRuntime(exe); ok {
		t.Fatal("ambiguous manifest")
	}
	delete(hashes, "sdl2.dll")
	write()
	if err := os.WriteFile(filepath.Join(dir, "SDL2.DLL"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, ok := displayRuntime(exe); ok {
		t.Fatal("changed DLL accepted")
	}
}

func TestCCBoxGPUDefault(t *testing.T) {
	for _, c := range []struct {
		flag string
		want bool
	}{{"", true}, {"1", true}, {"0", false}, {"no", false}} {
		t.Setenv("CCBOX_GPU_DISPLAY", c.flag)
		if displayAllowed() != c.want {
			t.Fatal("unexpected graphics policy for", c.flag)
		}
	}
}
func TestCCBoxExistingHeadlessRuntime(t *testing.T) {
	root := os.Getenv("CCBOX_TEST_HEADLESS")
	if root == "" {
		t.Skip("supply CCBOX_TEST_HEADLESS")
	}
	exe := filepath.Join(root, "qemu-system-x86_64.exe")
	if _, e := os.Stat(exe); e != nil {
		t.Fatal(e)
	}
	if _, ok := displayRuntime(exe); ok {
		t.Fatal("unmodified runtime enabled GPU")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	if !probePrelaunch(ctx, exe, root, []string{"-S", "-machine", "q35,accel=tcg", "-nodefaults", "-no-user-config", "-nic", "none", "-vga", "none", "-display", "none", "-qmp", "stdio"}, nil) {
		t.Fatal("standard diskless QMP handshake failed")
	}
	if probeDisplay(t.Context(), exe, root, displayPlan{}) {
		t.Fatal("headless runtime cannot serve SDL")
	}
}

// Explicit hardware check for a fresh developer build. No guest disk or network.
func TestCCBoxHardwarePreflight(t *testing.T) {
	root := os.Getenv("CCBOX_TEST_GPU_RUNTIME")
	if root == "" {
		t.Skip("supply CCBOX_TEST_GPU_RUNTIME on a graphics runner")
	}
	t.Setenv("CCBOX_GPU_DISPLAY", "")
	gpu, err := ProbeHostGPU()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("DXGI hardware %s, %d MiB, integrated=%v", gpu.Name, gpu.DedicatedMiB, gpu.Integrated)
	exe := filepath.Join(root, "qemu-system-x86_64.exe")
	side, p := prepareDisplay(t.Context(), exe, []string{"-display", "none", "-vga", "none"}, t.TempDir())
	if side == exe || !p.enabled() {
		t.Fatal("no usable hardware path, falling back to VNC")
	}
	t.Logf("QEMU prelaunch passed with %s", p.renderer)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ccbox-gpu-failed"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{dir, t.TempDir()} {
		if d != dir {
			t.Setenv("CCBOX_GPU_DISPLAY", "0")
		}
		if file, p := prepareDisplay(t.Context(), exe, []string{"-display", "none", "-vga", "none"}, d); file != exe || p.enabled() {
			t.Fatal("VNC override ignored")
		}
	}
}
