// SPDX-License-Identifier: Apache-2.0
// CCBox Windows graphics adapter. Device and renderer selection informed by
// Claude Cage a2410145 (MIT, see NOTICE). This never edits the instance YAML.
package qemu

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
)

type HostGPU struct {
	Name         string
	VendorID     uint32
	DedicatedMiB uint64
	Integrated   bool
	Blob         bool
}

type displayPlan struct {
	args, env []string
	renderer  string
}

func (p displayPlan) enabled() bool { return p.renderer != "" }

const ccboxDevice = "virtio-gpu-gl-pci,id=cage-gpu,max_outputs=1,xres=2880,yres=1800"
const ccboxSDL = "sdl,gl=core,window-close=off"

func blobFits(args []string, available uint64) bool {
	machine, memory := slices.Index(args, "-machine"), slices.Index(args, "-m")
	if machine < 0 || machine+1 >= len(args) || memory < 0 || memory+1 >= len(args) ||
		!slices.Contains(strings.Split(args[machine+1], ","), "accel=whpx") {
		return false
	}
	guest, err := strconv.ParseUint(args[memory+1], 10, 32)
	// Lima passes the guest memory in MiB. Reserve 1 GiB each for the
	// Windows host and the optional virtio-gpu host-visible aperture.
	return err == nil && guest > 0 && (guest+2048)<<20 <= available
}

func (p displayPlan) device() string {
	if p.renderer == "zink-blob" {
		return ccboxDevice + ",blob=on,hostmem=1024M"
	}
	return ccboxDevice
}

func (p displayPlan) probeArgs() []string {
	// Never give a probe the instance disk, firmware variables, networking, or control sockets.
	return []string{"-S", "-machine", "q35,accel=tcg", "-nodefaults", "-no-user-config", "-nic", "none", "-vga", "none", "-display", ccboxSDL, "-device", p.device(), "-qmp", "stdio"}
}
func selectDisplay(ctx context.Context, args []string, gpu HostGPU, probe func(context.Context, displayPlan) bool) displayPlan {
	plain := displayPlan{args: args}
	display, vga := slices.Index(args, "-display"), slices.Index(args, "-vga")
	if ctx.Err() != nil || gpu.Name == "" || gpu.VendorID == 0 || display < 0 || display+1 >= len(args) || args[display+1] != "none" || vga < 0 || vga+1 >= len(args) || args[vga+1] != "none" {
		return plain
	}
	for i, arg := range args {
		if arg == "-display" && i != display || arg == "-vnc" || strings.HasPrefix(arg, "virtio-gpu") || strings.HasPrefix(arg, "virtio-vga") {
			return plain
		}
	}
	// Integrated adapters prefer D3D12. Do not change
	// guest MTRRs. A discrete GPU can try Vulkan via Zink first.
	modes := []string{"d3d12"}
	if !gpu.Integrated && gpu.VendorID != 0x8086 {
		modes = []string{"zink", "d3d12"}
		if gpu.Blob {
			modes = []string{"zink-blob", "zink", "d3d12"}
		}
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return plain
	}
	token := hex.EncodeToString(id[:])
	for _, mode := range modes {
		if ctx.Err() != nil {
			break
		}
		driver := strings.TrimSuffix(mode, "-blob")
		p := displayPlan{args: slices.Clone(args), renderer: mode, env: []string{"CAGE_SDL_EMBED=1", "SDL_WINDOWS_DPI_AWARENESS=permonitorv2", "SDL_VIDEO_MINIMIZE_ON_FOCUS_LOSS=0", "GALLIUM_DRIVER=" + driver, "CCBOX_DISPLAY_ID=" + token}}
		if mode == "zink-blob" {
			p.env = append(p.env, "VIRGL_WIN32_MEASURE_MAP_CACHE=1")
		}
		if driver == "zink" {
			p.env = append(p.env, "CAGE_SDL_CLOAK=1")
		} else {
			p.env = append(p.env, "MESA_D3D12_DEFAULT_ADAPTER_NAME="+gpu.Name)
		}
		p.args[display+1] = ccboxSDL
		p.args = append(p.args, "-device", p.device(), "-fw_cfg", "name=opt/org.ccbox/display,string="+token)
		if probe(ctx, p) && ctx.Err() == nil {
			return p
		}
	}
	return plain
}
