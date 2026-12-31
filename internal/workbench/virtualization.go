package workbench

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"runtime"
	"time"

	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/host"
)

// Replaced in tests: build hosts have no KVM and are not Windows.
var (
	installFreeGiB       = host.FreeGiB
	checkVirtualization  = host.CheckVirtualization
	enableVirtualization = host.EnableWindowsVirtualization
	restartIntoFirmware  = host.RestartIntoFirmware
	restartWindows       = host.RestartWindows
	windowsHost          = runtime.GOOS == "windows"
)

// virtualizationBlocked checks a host before a Linux guest image is
// downloaded. Existing environments keep their own start-time checks.
func (s *Server) virtualizationBlocked(ctx context.Context) (host.VirtualizationReport, bool) {
	report := s.installationReport(ctx)
	return report, !report.Ready
}

func writeVirtualizationBlocked(w http.ResponseWriter, report host.VirtualizationReport) {
	if report.State != "disk" {
		w.Header().Set("X-Cage-Recovery", "virtualization")
	} else {
		w.Header().Set("X-Cage-Recovery", "disk")
	}
	http.Error(w, report.Summary, http.StatusConflict)
}

// freshLinuxInstall reports whether starting now would create the first
// environment, which is when a Linux guest image is downloaded.
func (s *Server) freshLinuxInstall() bool {
	loc, err := cage.GetStorageLocation(s.profile)
	return err == nil && !loc.HasEnvironment
}

func (s *Server) virtualization(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.hasTrustedView(r) || !s.localVMStorage() {
		http.Error(w, "请在本机 CCBox 窗口检查虚拟化", http.StatusForbidden)
		return
	}
	if r.Method == http.MethodGet {
		report := s.installationReport(r.Context())
		if !s.virtualizationMu.TryLock() {
			http.Error(w, "正在处理虚拟化设置，请稍后重新检测", http.StatusConflict)
			return
		}
		defer s.virtualizationMu.Unlock()
		if report.Ready || report.State == "disk" {
			s.virtualizationRestartUntil = time.Time{}
		} else if time.Now().Before(s.virtualizationRestartUntil) {
			report = pendingVirtualizationRestart(report)
		}
		// The picker can still change destinations. Verify the saved path on submit.
		if report.State == "disk" {
			report = host.VirtualizationReport{State: host.VirtReady, Ready: true, Warnings: []string{report.Summary}}
		}
		jsonReply(w, report)
		return
	}
	var input struct {
		Action string `json:"action"`
	}
	if !readJSON(w, r, &input, 256) {
		return
	}
	if !windowsHost {
		http.Error(w, "此操作仅适用于 Windows", http.StatusConflict)
		return
	}
	if !s.virtualizationMu.TryLock() {
		http.Error(w, "虚拟化操作正在执行，请稍后重新检测", http.StatusConflict)
		return
	}
	defer s.virtualizationMu.Unlock()
	report := checkVirtualization(r.Context())
	if report.Ready {
		s.virtualizationRestartUntil = time.Time{}
	}
	if time.Now().Before(s.virtualizationRestartSent) {
		http.Error(w, "已发起重启，请勿重复操作", http.StatusConflict)
		return
	}
	var err error
	switch input.Action {
	case "enable":
		if s.busy() {
			http.Error(w, "有任务正在运行，请等待完成或停止后再修改设置", http.StatusConflict)
			return
		}
		if !report.CanEnable || time.Now().Before(s.virtualizationRestartUntil) {
			http.Error(w, "当前状态无需启用，请按页面提示处理", http.StatusConflict)
			return
		}
		err = enableVirtualization(r.Context())
	case "restart", "firmware":
		if s.busy() {
			http.Error(w, "有任务正在运行，请等待完成或停止后再重启", http.StatusConflict)
			return
		}
		if input.Action == "firmware" {
			if report.Ready || !report.FirmwareRestart {
				http.Error(w, "当前状态无需进入固件设置", http.StatusConflict)
				return
			}
			err = restartIntoFirmware(r.Context())
		} else {
			if report.Ready || report.FirmwareRestart || (!report.NeedsRestart && !time.Now().Before(s.virtualizationRestartUntil)) {
				http.Error(w, "当前无需普通重启，请重新检测并按提示处理", http.StatusConflict)
				return
			}
			err = restartWindows(r.Context())
		}
	default:
		http.Error(w, "未知的虚拟化操作", http.StatusBadRequest)
		return
	}
	if err != nil {
		requestError(w, err)
		return
	}
	if input.Action != "enable" {
		s.virtualizationRestartUntil = time.Time{}
		s.virtualizationRestartSent = time.Now().Add(30 * time.Second)
		jsonReply(w, map[string]bool{"restarting": true})
		return
	}
	// Windows applies the feature and launch setting at the next restart.
	after := checkVirtualization(r.Context())
	if !after.Ready {
		s.virtualizationRestartUntil = time.Now().Add(10 * time.Minute)
		after = pendingVirtualizationRestart(after)
	} else {
		s.virtualizationRestartUntil = time.Time{}
	}
	jsonReply(w, after)
}

// Preserve independent blockers (notably firmware) across refreshes. The
// process-local deadline expires automatically and cannot survive a reboot.
func pendingVirtualizationRestart(after host.VirtualizationReport) host.VirtualizationReport {
	after.CanEnable = false
	after.NeedsRestart = true
	switch after.State {
	case host.VirtFeatureOff, host.VirtHypervisorOff, host.VirtRebootPending:
		after = host.VirtualizationReport{State: host.VirtRebootPending,
			Summary: "设置已完成，重启电脑后生效。", NeedsRestart: true,
			Steps: []string{"保存其他程序中的工作，点击「立即重启」或手动重启电脑。", "重启后回到 CCBox 继续安装。"}}
	case host.VirtFirmwareOff:
		after.Steps = append([]string{"Windows 设置已更改，需要重启生效。请同时完成 BIOS 设置。"}, after.Steps...)
	default:
		after.Steps = append([]string{"Windows 设置已更改，需要重启生效。请同时处理下列问题。"}, after.Steps...)
	}
	return after
}

type installationResources struct {
	diskKnown, commitKnown bool
	freeGiB, memoryGiB     int
	commit                 uint64
}

func (s *Server) installationReport(ctx context.Context) host.VirtualizationReport {
	report := checkVirtualization(ctx)
	if !report.Ready || !s.freshLinuxInstall() {
		return report
	}
	var resources installationResources
	// The state anchor follows the configured storage, including custom volumes.
	resources.freeGiB, resources.diskKnown = installFreeGiB(filepath.Join(s.profile, "state"))
	resources.commit, resources.commitKnown = host.WindowsCommitAvailable()
	if resources.commitKnown {
		resources.memoryGiB, _, _ = cage.ConfiguredResourceLimits(s.configPath)
	}
	return resources.apply(report)
}

func (r installationResources) apply(report host.VirtualizationReport) host.VirtualizationReport {
	if !report.Ready {
		return report
	}
	// A sparse disk need not fit at its maximum size. Reject only a nearly
	// exhausted destination. Image-specific checks account for downloads.
	if r.diskKnown && r.freeGiB < 1 {
		return host.VirtualizationReport{State: "disk", Summary: "环境所在磁盘可用空间不足 1 GiB，请释放空间或选择其他存储位置后重试。请保留原有环境文件。"}
	}
	if r.diskKnown && r.freeGiB < cage.MinDiskGiB {
		report.Warnings = append(report.Warnings, fmt.Sprintf("当前磁盘剩余 %d GiB，建议为系统镜像和环境文件预留至少 %d GiB。可释放空间或更换存储位置。", r.freeGiB, cage.MinDiskGiB))
	}
	if r.commitKnown && r.memoryGiB > 0 && r.commit < uint64(r.memoryGiB)<<30 {
		report.Warnings = append(report.Warnings, fmt.Sprintf("Windows 可提交内存不足 %d GiB，请先关闭占用内存较多的程序。", r.memoryGiB))
	}
	return report
}
