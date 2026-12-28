// SPDX-License-Identifier: Apache-2.0
package qemu

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"github.com/sirupsen/logrus"
	"golang.org/x/sys/windows"
)

// Mirrors internal/host/commit_windows.go. Lima is a separate Go module.
var ccboxPerformanceInfo = windows.NewLazySystemDLL("psapi.dll").NewProc("GetPerformanceInfo")

// displayCommitAvailable measures system-wide commit, including the page
// file. It is advisory: a missing sample must never prevent an existing boot.
func displayCommitAvailable() (uint64, bool) {
	var info struct {
		Size                              uint32
		Total, Limit, Peak                uintptr
		Physical, Available, Cache        uintptr
		Kernel, Paged, NonPaged, PageSize uintptr
		Handles, Processes, Threads       uint32
	}
	info.Size = uint32(unsafe.Sizeof(info))
	if ccboxPerformanceInfo.Find() != nil {
		return 0, false
	}
	if ok, _, _ := ccboxPerformanceInfo.Call(uintptr(unsafe.Pointer(&info)), uintptr(info.Size)); ok == 0 {
		return 0, false
	}
	return displayCommitHeadroom(uint64(info.Limit), uint64(info.Total), uint64(info.PageSize))
}
func displayCommitHeadroom(limit, total, page uint64) (uint64, bool) {
	if page == 0 || limit == 0 || total > limit || limit-total > ^uint64(0)/page {
		return 0, false
	}
	return (limit - total) * page, true
}

func displayRuntime(exe string) (string, bool) {
	// Only a sibling included by the CCBox builder. Never search PATH for
	// a graphics driver, use the working directory, or load its DLLs here.
	if !filepath.IsAbs(exe) || !strings.EqualFold(filepath.Base(exe), "qemu-system-x86_64.exe") {
		return "", false
	}
	root := filepath.Join(filepath.Dir(exe), "ccbox-gpu")
	info, e := os.Lstat(root)
	if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", false
	}
	manifest, e := os.ReadFile(filepath.Join(root, "display.json"))
	var manifestFiles map[string]string
	if e != nil || len(manifest) > 65536 || json.Unmarshal(manifest, &manifestFiles) != nil {
		return "", false
	}
	hashes := make(map[string]string, len(manifestFiles))
	for name, digest := range manifestFiles {
		key := strings.ToLower(name)
		if _, duplicate := hashes[key]; duplicate {
			return "", false
		}
		hashes[key] = digest
	}
	for _, name := range []string{"qemu-system-x86_64.exe", "opengl32.dll", "libgallium_wgl.dll", "libegl.dll", "libglesv2.dll", "dxil.dll", "sdl2.dll"} {
		if len(hashes[name]) != 64 {
			return "", false
		}
	}
	entries, e := os.ReadDir(root)
	if e != nil {
		return "", false
	}
	seen := 0
	for _, entry := range entries {
		name := entry.Name()
		if !strings.EqualFold(filepath.Ext(name), ".dll") && !strings.EqualFold(filepath.Ext(name), ".exe") {
			continue
		}
		if !entry.Type().IsRegular() {
			return "", false
		}
		f, e := os.Open(filepath.Join(root, name))
		if e != nil {
			return "", false
		}
		h := sha256.New()
		n, e := io.Copy(h, f)
		f.Close()
		if e != nil || n == 0 || !strings.EqualFold(hashes[strings.ToLower(name)], hex.EncodeToString(h.Sum(nil))) {
			return "", false
		}
		seen++
	}
	return filepath.Join(root, "qemu-system-x86_64.exe"), seen == len(hashes)
}

func qmpReady(data []byte) bool {
	for _, line := range bytes.Split(data, []byte("\n")) {
		var resp struct {
			ID     int
			Result struct {
				Status  string
				Running bool
			} `json:"return"`
		}
		if json.Unmarshal(line, &resp) == nil && resp.ID == 2 && resp.Result.Status == "prelaunch" && !resp.Result.Running {
			return true
		}
	}
	return false
}

func probeDisplay(parent context.Context, exe, root string, p displayPlan) bool {
	ctx, cancel := context.WithTimeout(parent, 6*time.Second)
	defer cancel()
	return probePrelaunch(ctx, exe, root, p.probeArgs(), p.env)
}

func probePrelaunch(ctx context.Context, exe, root string, options, env []string) bool {
	args := append([]string{"-L", filepath.Join(root, "share")}, options...)
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = filepath.Dir(exe)
	cmd.Env = append(cmd.Environ(), env...)
	cmd.SysProcAttr = &windows.SysProcAttr{HideWindow: true}
	// Windows stdio can discard part of a pipelined command at the QMP
	// capabilities transition. Send one request per reply, ignoring events.
	input, err := cmd.StdinPipe()
	if err != nil {
		return false
	}
	defer input.Close()
	output, err := cmd.StdoutPipe()
	if err != nil {
		return false
	}
	defer output.Close()
	if cmd.Start() != nil {
		return false
	}
	defer func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	dec := json.NewDecoder(output)
	var greeting struct{ QMP json.RawMessage }
	if dec.Decode(&greeting) != nil || len(greeting.QMP) == 0 {
		return false
	}
	for i, name := range []string{"qmp_capabilities", "query-status", "quit"} {
		if json.NewEncoder(input).Encode(map[string]any{"execute": name, "id": i + 1}) != nil {
			return false
		}
		for {
			var reply json.RawMessage
			if dec.Decode(&reply) != nil {
				return false
			}
			var result struct {
				ID    int
				Event string
				Value json.RawMessage `json:"return"`
			}
			if json.Unmarshal(reply, &result) != nil {
				return false
			}
			if result.Event != "" {
				continue
			}
			if result.ID != i+1 || result.Value == nil || (i == 1 && !qmpReady(reply)) {
				return false
			}
			break
		}
	}
	_ = input.Close()
	return cmd.Wait() == nil
}

func displayAllowed() bool {
	flag := os.Getenv("CCBOX_GPU_DISPLAY")
	return flag == "" || flag == "1"
}

func prepareDisplay(ctx context.Context, exe string, args []string, instance string) (string, displayPlan) {
	plain := displayPlan{args: args}
	if !displayAllowed() || instance == "" {
		return exe, plain
	}
	remote, _, _ := windows.NewLazySystemDLL("user32.dll").NewProc("GetSystemMetrics").Call(0x1000)
	if remote != 0 {
		return exe, plain
	}
	if _, err := os.Lstat(filepath.Join(instance, "ccbox-gpu-failed")); !os.IsNotExist(err) {
		return exe, plain
	}
	side, ok := displayRuntime(exe)
	if !ok {
		return exe, plain
	}
	gpu, err := ProbeHostGPU()
	if err != nil {
		return exe, plain
	}
	if os.Getenv("CCBOX_GPU_BLOB") == "1" {
		available, known := displayCommitAvailable()
		gpu.Blob = known && blobFits(args, available)
	}
	root := filepath.Dir(exe)
	plan := selectDisplay(ctx, args, gpu, func(ctx context.Context, p displayPlan) bool { return probeDisplay(ctx, side, root, p) })
	if !plan.enabled() {
		logrus.Info("CCBox GPU probe failed; retaining VNC")
		return exe, plain
	}
	plan.args = append([]string{"-L", filepath.Join(root, "share")}, plan.args...)
	logrus.Infof("CCBox GPU: %s, SDL with VNC standby", plan.renderer)
	return side, plan
}
