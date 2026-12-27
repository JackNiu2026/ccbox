package host

import (
	"context"
	"os"
	"runtime"
	"strings"
)

// Virtualization states reported before a Linux guest is installed. Each one
// maps to a different remedy, so the user is never sent to firmware settings
// when a Windows feature or a restart is all that is missing.
const (
	VirtReady           = "ready"
	VirtFeatureOff      = "feature-off"    // Windows Hypervisor Platform is not enabled
	VirtRebootPending   = "reboot-pending" // a feature change waits for a restart
	VirtHypervisorOff   = "hypervisor-off" // enabled, but the hypervisor did not start
	VirtFirmwareOff     = "firmware-off"   // CPU virtualization is disabled in firmware
	VirtNestedVM        = "nested-vm"      // this computer is itself a virtual machine
	VirtQueryFailed     = "query-failed"   // Windows did not answer the status query
	VirtKVMMissing      = "kvm-missing"    // Linux: /dev/kvm does not exist
	VirtKVMPermission   = "kvm-permission" // Linux: /dev/kvm exists but is not usable
	VirtWSL             = "wsl"            // Linux inside WSL without nested virtualization
	firmwareAdvancedW11 = "Windows 11：设置 → 系统 → 恢复 → 高级启动「立即重新启动」→ 疑难解答 → 高级选项 → UEFI 固件设置"
	firmwareAdvancedW10 = "Windows 10：设置 → 更新和安全 → 恢复 → 高级启动「立即重新启动」→ 疑难解答 → 高级选项 → UEFI 固件设置"
)

// FirmwareGuide tells the user how to reach the CPU virtualization switch.
type FirmwareGuide struct {
	Vendor   string   `json:"vendor,omitempty"`
	Keys     string   `json:"keys"`
	Option   string   `json:"option"`
	Location string   `json:"location,omitempty"`
	Windows  []string `json:"windows,omitempty"`
}

// VirtualizationReport is what the installer shows before downloading a
// Linux guest image.
type VirtualizationReport struct {
	Warnings []string `json:"warnings,omitempty"`
	State    string   `json:"state"`
	Ready    bool     `json:"ready"`
	Summary  string   `json:"summary"`
	Steps    []string `json:"steps,omitempty"`
	// CanEnable offers the one-click fix: enable Windows Hypervisor Platform
	// and restore the hypervisor launch setting, with administrator consent.
	CanEnable bool `json:"can_enable,omitempty"`
	// NeedsRestart offers a restart after a change that Windows applies at boot.
	NeedsRestart bool `json:"needs_restart,omitempty"`
	// FirmwareRestart offers restarting straight into firmware settings.
	FirmwareRestart bool           `json:"firmware_restart,omitempty"`
	Firmware        *FirmwareGuide `json:"firmware,omitempty"`
	Detail          string         `json:"detail,omitempty"`
}

// CheckVirtualization reports whether this host can run a Linux guest.
func CheckVirtualization(ctx context.Context) VirtualizationReport {
	switch runtime.GOOS {
	case "windows":
		return windowsVirtualization(ctx)
	case "linux":
		_, statErr := os.Stat("/dev/kvm")
		report := ClassifyLinuxVirtualization(LinuxVirtualizationFacts{
			KVMExists: statErr == nil, KVMUsable: statErr == nil && canReadWrite("/dev/kvm"),
			InKVMGroup: inGroup("kvm"), WSL: WSLVersion(),
		})
		if !report.Ready {
			return report
		}
		return probeNativePlatform(ctx)
	case "darwin":
		return probeNativePlatform(ctx)
	default:
		return readyReport()
	}
}

// A positive capability flag alone does not prove that a VM can be created.
func platformProbeReport(backend, detail string) VirtualizationReport {
	if detail == "" {
		return readyReport()
	}
	steps := []string{"请检查可用内存及系统策略，关闭不需要的虚拟机后重新检测。", "若在云电脑或虚拟机内运行，请管理员核实嵌套虚拟化。仍失败时请导出诊断包并附上错误代码。"}
	if backend == "HVF" {
		steps = []string{"请检查此 Mac 的硬件与系统虚拟化支持。虚拟机内运行时，请核实外层系统是否支持嵌套虚拟化。", "若仍失败，请导出诊断包。"}
	}
	return VirtualizationReport{State: "probe-failed", Summary: backend + " 虚拟化能力检查未通过。", Detail: detail, Steps: steps}
}

func readyReport() VirtualizationReport {
	return VirtualizationReport{State: VirtReady, Ready: true, Summary: "这台电脑的虚拟化已就绪。"}
}

// WindowsVirtualizationFacts are gathered without administrator rights.
// Pointer fields are nil when Windows did not answer that query.
type WindowsVirtualizationFacts struct {
	PlatformInstalled bool // WinHvPlatform.dll is loadable
	BoardVendor       string
	SLAT              *bool
	Monitor           *bool
	QueryDetail       string
	QueryStatus       uintptr // HRESULT of WHvGetCapability(HypervisorPresent)
	QueryValue        uint64
	FeatureEnabled    *bool // Win32_OptionalFeature HypervisorPlatform
	HypervisorPresent *bool // Win32_ComputerSystem.HypervisorPresent
	FirmwareEnabled   *bool // Win32_Processor.VirtualizationFirmwareEnabled
	RebootPending     bool
	Manufacturer      string
	Model             string
	CPUVendor         string // Win32_Processor.Manufacturer
	Windows11         bool
}

// ClassifyWindowsVirtualization turns the gathered facts into one remedy.
// The order matters: a running hypervisor wins, then conditions the user
// cannot fix from Windows, then the ones a restart or the one-click fix
// resolves.
func ClassifyWindowsVirtualization(f WindowsVirtualizationFacts) VirtualizationReport {
	queryErr := error(nil)
	if f.PlatformInstalled {
		queryErr = whvHypervisorPresent(f.QueryStatus, f.QueryValue)
		if queryErr == nil {
			return readyReport()
		}
	}
	featureOff := f.FeatureEnabled != nil && !*f.FeatureEnabled
	nested := isVirtualMachine(f.Manufacturer, f.Model)
	guide := firmwareGuide(f.Manufacturer, f.CPUVendor, f.Windows11)
	if guide.Vendor == "" && f.BoardVendor != "" {
		guide = firmwareGuide(f.BoardVendor, f.CPUVendor, f.Windows11)
	}
	switch {
	case nested && featureOff:
		return VirtualizationReport{State: VirtNestedVM, CanEnable: true, Summary: "检测到虚拟机或云电脑，当前 Windows 虚拟机监控程序平台未启用。", Steps: []string{"先请管理员确认外层主机允许嵌套虚拟化。", "确认后，在当前 Windows 中点击「一键启用」，保存工作并按提示重启。"}}
	case nested:
		return VirtualizationReport{State: VirtNestedVM,
			Summary: "检测到虚拟机或云电脑，请确认当前系统及外层主机的虚拟化设置。",
			Steps: []string{
				"请管理员检查外层主机是否已开放嵌套虚拟化（Hyper-V：Set-VMProcessor -ExposeVirtualizationExtensions $true；VMware：勾选“虚拟化 Intel VT-x/EPT 或 AMD-V/RVI”）。",
				"无法修改宿主设置时，请在实体电脑上安装 CCBox，或使用云端部署（通过 SSH 连接 Linux 服务器）。",
			},
			CanEnable: false}
	// Windows reports the firmware switch as off whenever a hypervisor is
	// already running, so it is only meaningful without one.
	case f.FirmwareEnabled != nil && !*f.FirmwareEnabled && f.HypervisorPresent != nil && !*f.HypervisorPresent:
		steps := []string{
			"重启电脑并进入 BIOS/UEFI 设置：" + guide.Keys + "。",
			"找到「" + guide.Option + "」，改为 Enabled（启用），保存并退出（通常按 F10）。",
		}
		if guide.Location != "" {
			steps[1] = "在「" + guide.Location + "」中找到「" + guide.Option + "」，改为 Enabled（启用），保存并退出（通常按 F10）。"
		}
		if featureOff {
			steps = append(steps, "回到 Windows 后重新检测。若 Windows 虚拟机监控程序平台仍未启用，请点击「一键启用」并按提示操作。")
		}
		return VirtualizationReport{State: VirtFirmwareOff,
			Summary: "这台电脑的 CPU 虚拟化在 BIOS/UEFI 中处于关闭状态，需要先在固件设置中开启。",
			Steps:   steps, Firmware: &guide, FirmwareRestart: true, CanEnable: featureOff}
	case f.HypervisorPresent != nil && !*f.HypervisorPresent && f.FirmwareEnabled != nil && *f.FirmwareEnabled && ((f.SLAT != nil && !*f.SLAT) || (f.Monitor != nil && !*f.Monitor)):
		return VirtualizationReport{State: "cpu-check", Summary: "系统未报告完整的 CPU 虚拟化能力（VT-x/AMD-V 或 SLAT）。", Steps: []string{"请按处理器型号核对虚拟化及二级地址转换支持情况。", "若为云电脑或受管理设备，请管理员检查虚拟化扩展是否开放，再重新检测。"}}
	case featureOff:
		return VirtualizationReport{State: VirtFeatureOff,
			Summary: "Windows 虚拟机监控程序平台（Windows Hypervisor Platform）尚未启用。",
			Steps: []string{
				"点击「一键启用」，在 Windows 弹出的管理员授权窗口中选择“是”。",
				"启用完成后重启电脑，回到 CCBox 继续安装。",
				"也可以手动启用：控制面板 → 程序 → 启用或关闭 Windows 功能 → 勾选「Windows 虚拟机监控程序平台」→ 确定并重启。",
			},
			CanEnable: true}
	case !f.PlatformInstalled || !errorsIsNotRunning(queryErr) || f.FeatureEnabled == nil || f.FirmwareEnabled == nil || f.HypervisorPresent == nil || *f.HypervisorPresent:
		detail := f.QueryDetail
		if queryErr != nil && !errorsIsNotRunning(queryErr) {
			detail = queryErr.Error()
		}
		steps := []string{"点击「重新检测」。若仍失败，请检查 Windows 功能中「Windows 虚拟机监控程序平台」的状态。", "受管理电脑请联系管理员检查系统策略，或导出诊断包并附上错误代码。"}
		if f.RebootPending {
			steps = append(steps, "系统还有待处理的更新，暂无法确认是否与虚拟化有关。")
		}
		return VirtualizationReport{State: VirtQueryFailed, Summary: "当前无法确认 Windows 虚拟化状态。", Steps: steps, Detail: detail}
	case f.RebootPending:
		return VirtualizationReport{State: VirtRebootPending, Summary: "平台已启用但尚未运行，Windows 有待生效的更改。", NeedsRestart: true, Steps: []string{"保存工作并重启一次，回到 CCBox 重新检测。", "如果重启后仍未恢复，请检查系统启动配置或联系管理员，避免反复重启。"}}
	default:
		return VirtualizationReport{State: VirtHypervisorOff,
			Summary: "Windows 虚拟机监控程序平台已启用，但虚拟化没有随系统启动。",
			Steps: []string{
				"点击「一键启用」恢复系统启动时加载虚拟化（部分安卓模拟器、旧版 VirtualBox 或 VMware 会关闭这一设置），然后重启电脑。",
				"若仍失败，请联系管理员检查系统策略、虚拟化冲突和启动配置，并导出诊断包。",
				"如果以上都不是，可能是 BIOS/UEFI 中的 CPU 虚拟化未开启：" + guide.Keys + "，找到「" + guide.Option + "」并启用。",
			},
			CanEnable: true, Firmware: &guide}
	}
}

func errorsIsNotRunning(err error) bool { return err == errHypervisorNotRunning }

var virtualMachineMarkers = []string{"vmware", "virtualbox", "innotek", "qemu", "kvm", "xen", "parallels", "bochs",
	"amazon ec2", "google compute engine", "alibaba cloud", "tencent cloud", "openstack"}

func isVirtualMachine(manufacturer, model string) bool {
	m := strings.ToLower(manufacturer + " " + model)
	if strings.Contains(strings.ToLower(manufacturer), "microsoft") && strings.Contains(strings.ToLower(model), "virtual machine") {
		return true
	}
	for _, marker := range virtualMachineMarkers {
		if strings.Contains(m, marker) {
			return true
		}
	}
	return false
}

type vendorFirmware struct {
	match    []string
	name     string
	keys     string
	location string
}

// Common keys and menus; the exact layout varies by model and BIOS version.
var firmwareVendors = []vendorFirmware{
	{[]string{"lenovo"}, "联想", "开机出现标志时连续按 F2（部分机型为 Fn+F2）；ThinkPad 和台式机按 F1；也可在关机状态按机身的 Novo 小孔选择 BIOS Setup", "Configuration 或 Security → Virtualization"},
	{[]string{"dell"}, "戴尔", "开机出现 Dell 标志时连续按 F2", "Virtualization Support"},
	{[]string{"hp", "hewlett"}, "惠普", "开机时连续按 Esc 打开启动菜单，再按 F10 进入 BIOS 设置", "Advanced → System Options，或 Security → System Security"},
	{[]string{"asus"}, "华硕", "开机时连续按 F2（台式机主板多为 Del）", "Advanced → CPU Configuration"},
	{[]string{"acer"}, "宏碁", "开机时连续按 F2", "Main 或 Advanced"},
	{[]string{"micro-star", "msi"}, "微星", "开机时连续按 Del", "OC → CPU Features，或 Overclocking → Advanced CPU Configuration"},
	{[]string{"gigabyte"}, "技嘉", "开机时连续按 Del", "Tweaker → Advanced CPU Settings，或 Settings → Miscellaneous"},
	{[]string{"asrock"}, "华擎", "开机时连续按 F2 或 Del", "Advanced → CPU Configuration"},
	{[]string{"huawei"}, "华为", "开机出现标志时连续按 F2", ""},
	{[]string{"honor"}, "荣耀", "开机出现标志时连续按 F2", ""},
	{[]string{"xiaomi", "timi", "redmi"}, "小米", "开机出现标志时连续按 F2", ""},
	{[]string{"microsoft"}, "微软 Surface", "关机后按住音量加键，再按电源键，看到 Surface 标志后松开音量键", ""},
	{[]string{"mechrevo"}, "机械革命", "开机时连续按 F2", ""},
	{[]string{"hasee"}, "神舟", "开机时连续按 F2", ""},
	{[]string{"thunderobot"}, "雷神", "开机时连续按 F2", ""},
}

func firmwareGuide(manufacturer, cpuVendor string, windows11 bool) FirmwareGuide {
	option := "Intel Virtualization Technology（也可能写作 Intel VT、VT-x）或 SVM Mode（AMD 处理器，也可能写作 AMD-V）"
	switch cpu := strings.ToLower(cpuVendor); {
	case strings.Contains(cpu, "intel"):
		option = "Intel Virtualization Technology（也可能写作 Intel VT、VT-x）"
	case strings.Contains(cpu, "amd"):
		option = "SVM Mode（也可能写作 AMD-V、SVM、Virtualization）"
	}
	alternative := firmwareAdvancedW10
	if windows11 {
		alternative = firmwareAdvancedW11
	}
	guide := FirmwareGuide{Keys: "开机时连续按 Del 或 F2（品牌机也常用 F1、F10 或 Esc）", Option: option, Windows: []string{alternative}}
	m := strings.ToLower(manufacturer)
	for _, vendor := range firmwareVendors {
		for _, match := range vendor.match {
			if matchesVendor(m, match) {
				guide.Vendor, guide.Keys, guide.Location = vendor.name, vendor.keys, vendor.location
				return guide
			}
		}
	}
	return guide
}

// matchesVendor avoids "hp" matching inside unrelated words.
func matchesVendor(manufacturer, match string) bool {
	if len(match) > 3 {
		return strings.Contains(manufacturer, match)
	}
	for _, field := range strings.FieldsFunc(manufacturer, func(r rune) bool { return r < 'a' || r > 'z' }) {
		if field == match {
			return true
		}
	}
	return false
}

// LinuxVirtualizationFacts mirror the checks LinuxPrereqs performs at start.
type LinuxVirtualizationFacts struct {
	KVMExists  bool
	KVMUsable  bool
	InKVMGroup bool
	WSL        int
}

func ClassifyLinuxVirtualization(f LinuxVirtualizationFacts) VirtualizationReport {
	switch {
	case f.KVMExists && f.KVMUsable:
		return readyReport()
	case f.KVMExists && !f.InKVMGroup:
		return VirtualizationReport{State: VirtKVMPermission,
			Summary: "当前用户没有使用 KVM 虚拟化的权限。",
			Steps:   []string{"在终端运行：sudo usermod -aG kvm \"$USER\"", "注销并重新登录（或重启电脑）后，回到 CCBox 继续安装。"}}
	case f.KVMExists:
		return VirtualizationReport{State: VirtKVMPermission,
			Summary: "当前用户已在 kvm 组中，但仍无法访问 /dev/kvm。",
			Steps:   []string{"在终端运行 ls -l /dev/kvm 检查设备权限，确认属组为 kvm 且组可读写。", "修改后注销并重新登录，再回到 CCBox 继续安装。"}}
	case f.WSL == 1:
		return VirtualizationReport{State: VirtWSL,
			Summary: "当前运行在 WSL1 中，WSL1 无法运行虚拟机。",
			Steps:   []string{"在 Windows 中运行：wsl --set-version <发行版名称> 2，把发行版升级到 WSL2。"}}
	case f.WSL == 2:
		return VirtualizationReport{State: VirtWSL,
			Summary: "当前运行在 WSL2 中，未检测到 KVM 设备，请核实 Windows 嵌套虚拟化设置。",
			Steps:   []string{"在 Windows 中运行 wsl --update 更新 WSL，并确认 Windows 主机已开启虚拟化。", "也可以直接安装 Windows 版 CCBox。"}}
	default:
		guide := firmwareGuide("", "", false)
		guide.Windows = nil
		return VirtualizationReport{State: VirtKVMMissing,
			Summary: "未找到 KVM 设备（/dev/kvm），CPU 虚拟化可能在 BIOS/UEFI 中关闭，或当前系统本身是没有开放嵌套虚拟化的虚拟机。",
			Steps: []string{
				"重启电脑并进入 BIOS/UEFI 设置：" + guide.Keys + "，找到「" + guide.Option + "」并启用。",
				"在终端运行 sudo modprobe kvm_intel（AMD 处理器为 kvm_amd），确认内核已加载 KVM 模块。",
				"如果这台电脑是虚拟机，请在宿主上为它开启嵌套虚拟化。",
			},
			Firmware: &guide}
	}
}
