// SPDX-License-Identifier: Apache-2.0
package qemu

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestCCBoxDisplayPlan(t *testing.T) {
	args := []string{"-display", "none", "-vga", "none", "-drive", "disk-placeholder", "-accel", "whpx"}
	original := slices.Clone(args)
	for _, test := range []struct {
		vendor     uint32
		integrated bool
		want       string
	}{
		{0x10de, false, "zink,d3d12"}, {0x1002, false, "zink,d3d12"}, {0x8086, true, "d3d12"}, {0x1002, true, "d3d12"}, {0x8086, false, "d3d12"},
	} {
		gpu := HostGPU{Name: "hardware", VendorID: test.vendor, Integrated: test.integrated}
		var tried []string
		plan := selectDisplay(context.Background(), args, gpu, func(_ context.Context, p displayPlan) bool {
			tried = append(tried, p.renderer)
			if strings.Contains(strings.Join(p.probeArgs(), " "), "disk-placeholder") {
				t.Fatal("probe touched disk")
			}
			return p.renderer == "d3d12"
		})
		if strings.Join(tried, ",") != test.want || !plan.enabled() || !slices.Contains(plan.args, "disk-placeholder") || !slices.Contains(plan.args, "sdl,gl=core,window-close=off") || !strings.Contains(strings.Join(plan.args, " "), "virtio-gpu-gl-pci") || !slices.Contains(plan.env, "GALLIUM_DRIVER=d3d12") {
			t.Fatalf("wrong mode: %v %+v", tried, plan)
		}
		if !reflect.DeepEqual(args, original) {
			t.Fatal("mutated ordinary QEMU command")
		}
	}
}
func TestCCBoxBlobGuardAndDowngrade(t *testing.T) {
	args := []string{"-machine", "q35,accel=whpx,kernel-irqchip=off", "-m", "4096", "-display", "none", "-vga", "none"}
	if !blobFits(args, 6<<30) || blobFits(args, (6<<30)-1) || blobFits(args[2:], 8<<30) || blobFits(nil, 8<<30) {
		t.Fatal("expected WHPX and room for the whole VM, host reserve and blob aperture")
	}
	var attempts []string
	got := selectDisplay(t.Context(), args, HostGPU{Name: "discrete", VendorID: 0x10de, Blob: true}, func(_ context.Context, p displayPlan) bool {
		attempts = append(attempts, p.renderer)
		blob := p.renderer == "zink-blob"
		if strings.Contains(strings.Join(p.probeArgs(), " "), "blob=on,hostmem=1024M") != blob ||
			strings.Contains(strings.Join(p.args, " "), "blob=on,hostmem=1024M") != blob ||
			slices.Contains(p.env, "VIRGL_WIN32_MEASURE_MAP_CACHE=1") != blob ||
			slices.Contains(p.env, "GALLIUM_DRIVER=zink-blob") {
			t.Fatal("probe and boot mismatch")
		}
		return !blob
	})
	if got.renderer != "zink" || strings.Join(attempts, ",") != "zink-blob,zink" {
		t.Fatal(attempts)
	}
}
func TestCCBoxNeverBreakVNC(t *testing.T) {
	args := []string{"-display", "none", "-vga", "none"}
	gpu := HostGPU{Name: "discrete", VendorID: 0x10de}
	failures := 0
	p := selectDisplay(t.Context(), args, gpu, func(context.Context, displayPlan) bool { failures++; return false })
	if p.enabled() || !slices.Equal(p.args, args) || len(p.env) != 0 || failures != 2 {
		t.Fatalf("failed probes did not restore VNC: %+v", p)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	for _, row := range []struct {
		ctx  context.Context
		args []string
		gpu  HostGPU
	}{{cancelled, args, gpu}, {t.Context(), []string{"-display", "vnc"}, gpu}, {t.Context(), args, HostGPU{}}, {t.Context(), append(slices.Clone(args), "-device", "virtio-gpu"), gpu}} {
		got := selectDisplay(row.ctx, row.args, row.gpu, func(context.Context, displayPlan) bool { t.Fatal("unexpected probe"); return true })
		if got.enabled() || !slices.Equal(got.args, row.args) {
			t.Fatal("unexpected override")
		}
	}
}
