// SPDX-License-Identifier: Apache-2.0
package qemu

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// No disks, no network and no user profile. The same Linux image must pass
// with an actual virgl renderer and with the stock headless VNC runtime.
func TestCCBoxDisklessGraphics(t *testing.T) {
	fixture := os.Getenv("CCBOX_TEST_GRAPHICS_FIXTURE")
	src := os.Getenv("CCBOX_TEST_SOURCE")
	root := os.Getenv("CCBOX_TEST_HEADLESS")
	if fixture == "" || src == "" || root == "" {
		t.Skip("requires CCBox diskless graphics fixture")
	}
	for _, mode := range []string{"VNC", "Auto", "NoSeat", "D3D12"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 100*time.Second)
			defer cancel()
			dir := t.TempDir()
			log := filepath.Join(dir, "guest.log")
			args := []string{"-machine", "q35,accel=whpx,kernel-irqchip=off", "-cpu", whpxQEMU64(), "-m", "3072", "-smp", "2", "-no-reboot", "-nodefaults", "-no-user-config", "-display", "none", "-vga", "none", "-nic", "none", "-monitor", "none", "-serial", "file:" + log,
				"-kernel", filepath.Join(fixture, "vmlinuz"), "-initrd", filepath.Join(fixture, "initrd.gz"), "-append", "console=ttyS0 panic=1 quiet"}
			for key, file := range map[string]string{"launcher": "scripts/gpu-display/display.py", "test": "tests/gpu/guest.sh", "check": "tests/gpu/check.py"} {
				args = append(args, "-fw_cfg", "name=opt/org.ccbox/"+key+",file="+strings.ReplaceAll(filepath.Join(src, file), ",", ",,"))
			}
			t.Setenv("CCBOX_GPU_DISPLAY", "")
			root := root
			if mode == "NoSeat" {
				args[slices.Index(args, "-append")+1] += " ccbox_no_seat"
			}
			if mode != "VNC" {
				root = os.Getenv("CCBOX_TEST_GPU_RUNTIME")
				if root == "" {
					t.Skip("requires graphics runtime")
				}
			}
			exe := filepath.Join(root, "qemu-system-x86_64.exe")
			side, p := prepareDisplay(ctx, exe, args, dir)
			if mode == "D3D12" && p.enabled() {
				gpu, err := ProbeHostGPU()
				if err != nil {
					t.Fatal(err)
				}
				// Simulate an unavailable Vulkan backend, then probe the real
				// hardware via D3D12, using the production fallback ordering.
				p = selectDisplay(ctx, args, gpu, func(ctx context.Context, opt displayPlan) bool {
					return opt.renderer == "d3d12" && probeDisplay(ctx, side, root, opt)
				})
				p.args = append([]string{"-L", filepath.Join(root, "share")}, p.args...)
			}
			if p.enabled() != (mode != "VNC") {
				t.Fatal("unexpected display selection", p.renderer)
			}
			if !p.enabled() {
				p.args = append([]string{"-L", filepath.Join(root, "share")}, p.args...)
			}
			t.Log("renderer", p.renderer)
			cmd := exec.CommandContext(ctx, side, p.args...)
			cmd.Dir = filepath.Dir(side)
			cmd.Env = append(cmd.Environ(), p.env...)
			cmd.SysProcAttr = &windows.SysProcAttr{HideWindow: true}
			var diagnostic chan string
			if helper := os.Getenv("CCBOX_TEST_DWM_APP"); (mode == "Auto" || mode == "D3D12") && helper != "" {
				diagnostic = make(chan string, 1)
				go func() {
					timer := time.NewTicker(100 * time.Millisecond)
					defer timer.Stop()
					defer close(diagnostic)
					for {
						select {
						case <-ctx.Done():
							return
						case <-timer.C:
							data, _ := os.ReadFile(log)
							if !strings.Contains(string(data), "CCBOX_GPU_RENDERING") {
								continue
							}
							for _, item := range p.env {
								if session, ok := strings.CutPrefix(item, "CCBOX_DISPLAY_ID="); ok {
									helperCmd := exec.CommandContext(ctx, helper, "display-live", session)
									buf, e := helperCmd.CombinedOutput()
									if e != nil {
										diagnostic <- "DWM failed: " + e.Error() + " " + string(buf)
									} else {
										diagnostic <- string(buf)
									}
									return
								}
							}
							return
						}
					}
				}()
			}
			out, err := cmd.CombinedOutput()
			cancel()
			if diagnostic != nil {
				reply := <-diagnostic
				t.Log("DWM:", reply)
				if strings.TrimSpace(reply) != "CCBOX_DWM_BOUND_AND_RELEASED" {
					t.Error("DWM did not bind and drop the current QEMU surface")
				}
			}
			data, _ := os.ReadFile(log)
			if len(data) > 14000 {
				data = data[len(data)-14000:]
			}
			t.Logf("QEMU %v: %s\nGuest: %s", err, out, data)
			want := "CCBOX_STANDARD_VNC"
			if mode == "Auto" || mode == "D3D12" {
				want = "CCBOX_GPU_RENDERING"
			}
			if mode == "NoSeat" && !strings.Contains(string(data), "CCBOX_NO_SEAT") {
				t.Error("did not exercise missing seat")
			}
			for _, marker := range []string{"CCBOX_RFB_PIXELS", "CCBOX_RFB_KEY", want, "CCBOX_FIXTURE_OK"} {
				if !strings.Contains(string(data), marker) {
					t.Errorf("missing %s", marker)
				}
			}
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
