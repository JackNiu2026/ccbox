package workbench

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/sylvinus/agent-vm/internal/host"
	"github.com/sylvinus/agent-vm/internal/usererror"
	"github.com/sylvinus/agent-vm/internal/vm"
)

const failureHelp = "在设置中导出诊断包，并附上出错时正在执行的操作。"

// Only recognize known diagnostics. Unrecognized process output stays in the
// existing operation log and never becomes an arbitrary user-facing message.
func executionFailure(action string, err error, output string) error {
	if reason, next, ok := imageDownloadFailure(output); ok {
		return usererror.New(action, reason, next, err)
	}
	if strings.Contains(output, vm.DirectoryProbeFailure) {
		return usererror.New(action, "多次检查后仍无法确认环境内的目录访问状态", "请稍后重试。若仍失败，请打开操作详情查看连接错误。", err)
	}
	if strings.Contains(output, vm.ErrStartPending.Error()) {
		return usererror.New(action, "虚拟机管理进程尚未就绪，启动状态待确认", "请稍候，再次启动时 CCBox 会检查已有进程。若持续无响应，请查看操作详情。", err)
	}
	lower := strings.ToLower(output)
	switch hostStartRecovery(lower) {
	case "memory":
		return usererror.New(action, "虚拟机内存分配失败", "请关闭占用内存较大的程序，检查可用内存及系统提交额度后重试。", err)
	case "virtualization":
		return usererror.New(action, "虚拟化后端初始化失败，请检查 WHPX、KVM 或 HVF 的可用状态", "重新检测本机虚拟化，并在操作详情中查看错误代码。", err)
	}
	if strings.Contains(lower, "lima needs 'qemu-") && strings.Contains(lower, "on path (not found).") && strings.Contains(lower, "install with:") {
		next := "请安装与本机架构匹配的 QEMU 和 qemu-img 后重试。"
		if cmd := host.LinuxQEMUInstallHint(); cmd != "" {
			next += " 可在终端运行 " + cmd
		}
		return usererror.New(action, "缺少 QEMU 虚拟机组件", next, err)
	}
	for _, rule := range []struct {
		patterns     []string
		reason, next string
	}{
		{[]string{"this looks like wsl1, which cannot run vms"}, "WSL1 无法运行虚拟机", "请升级至 WSL2 并确认支持嵌套虚拟化。"},
		{[]string{"this looks like wsl2 without nested virtualization"}, "WSL2 未开放嵌套虚拟化", "请确认宿主机已启用虚拟化，并在 WSL2 配置中启用嵌套虚拟化。"},
		{[]string{"/dev/kvm exists but you don't have read/write access"}, "当前用户没有 KVM 读写权限", "请检查 /dev/kvm 的属组和读写权限，加入 kvm 组后重新登录。"},
		{[]string{"/dev/kvm does not exist (kvm unavailable)"}, "未找到 KVM 设备", "请检查 BIOS/UEFI 虚拟化设置和 KVM 内核模块。虚拟机内还需要嵌套虚拟化支持。"},
		{[]string{"base vm not found"}, "基础模板缺失，无法创建或重置环境", "请先完成环境安装；已有环境的磁盘应保留，不要删除或重置个人数据。"},
		{[]string{"base vm setup did not complete"}, "基础模板尚未安装完成", "请继续环境安装后重试；已有环境的磁盘应保留，不要删除或重置个人数据。"},
		{[]string{"cage_windows_maintenance_authorization_canceled"}, "已取消 Windows 管理员授权", "请重新发起原操作，并在 Windows 系统授权窗口中确认。"},
		{[]string{"cage_windows_maintenance_authorization"}, "Windows 管理员授权窗口未能打开", "请从本机 CCBox 重新发起操作，并使用可完成管理员授权的 Windows 账户。"},
		{[]string{"cage_windows_maintenance_validation"}, "Windows 环境绑定或组件清单未通过校验", "请重新发起原操作，组件包仍无法核验时重新安装完整 CCBox 应用。"},
		{[]string{"cage_windows_maintenance_host_manager"}, "Windows 系统管理助手安装未完成", "请重试修复系统助手，仍失败时检查系统服务或安全软件记录并导出诊断包。"},
		{[]string{"cage_windows_maintenance_guest_connection"}, "Windows 客机连接未完成", "请启动并登录已绑定客机，使用该客机的管理员账户重试。"},
		{[]string{"cage_windows_maintenance_guest_components"}, "Windows 客机组件安装未完成", "请保持原客机运行，重试同步环境组件，仍失败时导出诊断包。"},
		{[]string{"cage_windows_maintenance_host_relay"}, "Windows 主机连接组件更新未完成", "请关闭占用连接组件的程序，再重试同步环境组件。"},
		{[]string{"cage_windows_maintenance_package_preparation"}, "Windows 组件包准备未完成", "请检查应用目录和系统盘空间后重试，更新工具时同时检查已选代理。"},
		{[]string{"cage_windows_maintenance_failed"}, "Windows 维护未完成", "请从 CCBox 重新发起原操作，仍失败时导出诊断包。"},
		{[]string{"claude desktop 在窗口出现前退出"}, "Claude Desktop 在窗口出现前退出", "请关闭其他 Claude Desktop 进程后重试。若仍失败，请使用“更新 / 修复安装”并导出诊断包。"},
		{[]string{"claude desktop 密钥环解锁失败"}, "Claude Desktop 密钥环解锁失败", "请使用原 CCBox 账户重新解锁。已有登录数据已保留，请勿重置密钥环。"},
		{[]string{"claude desktop 等待窗口超时", "claude desktop 启动超时"}, "Claude Desktop 等待窗口超时", "请检查环境资源占用后重试。若仍失败，请导出诊断包。"},
		{[]string{"claude desktop 图形会话启动失败", "图形会话未能启动"}, "Claude Desktop 图形会话启动失败", "请检查环境资源占用并导出诊断包。"},
		{[]string{"claude desktop 未能启动或密钥环未能解锁"}, "Claude Desktop 启动未完成", "已有登录数据已保留，请在设置中导出诊断包。"},
		{[]string{"claude desktop 文件服务未就绪", "desktop file service state=failed"}, "Claude Desktop 的文件服务已经退出", "请从 CCBox 重新打开 Claude Desktop；若应用反复退出，请在设置中查看资源用量并导出诊断包。"},
		{[]string{"curl: (7)", "connection refused"}, "目标服务没有接受连接", "请确认环境及所选代理已启动；文件传递时请重新打开接收文件的应用，再重试。"},
		{[]string{"no space left on device", "not enough space on the disk"}, "磁盘空间不足，无法继续写入", "请释放环境所在磁盘的空间后继续；不要删除 CCBox 的个人数据目录。"},
		{[]string{"dpkg was interrupted"}, "上次中断的软件安装未能自动补完，环境的软件包管理器仍停在未完成状态", "请重试一次；仍失败时在设置中导出诊断包。不要手动删除 dpkg 的状态或锁文件。"},
		{[]string{"could not get lock", "unable to acquire the dpkg", "another process using it"}, "环境中已有另一个软件安装或更新进程", "请等待当前安装结束后再继续；不要手动删除安装锁文件。"},
		{[]string{"temporary failure resolving", "could not resolve host", "curl: (6)"}, "下载服务器的域名解析失败", "请在网络与代理设置中检查所选节点和 DNS，再继续安装。"},
		{[]string{"curl: (28)", "connection timed out", "operation timed out"}, "下载或环境连接等待超时", "请检查所选代理是否可用，再继续；已保存的下载会尝试续传。"},
		{[]string{"curl: (60)", "certificate verify failed", "certificate verification failed"}, "下载服务器的证书验证未通过", "请检查电脑时间和所选代理；仍失败时导出诊断包，不要关闭证书验证。"},
		{[]string{"curl: (35)", "tls handshake failure", "tls handshake timeout"}, "下载时 TLS 握手未完成", "请检查所选代理与下载服务器能否连通，再重试本次操作。"},
		{[]string{"407 proxy authentication", "proxy authentication required"}, "代理服务器拒绝了当前登录凭据", "请在网络与代理设置中更新代理账号或订阅，再应用节点。"},
		{[]string{"permission denied", "access is denied"}, "系统拒绝访问安装所需的文件或程序", "请检查应用及环境目录的权限；若安全软件拦截了 CCBox，请先核实其拦截记录。"},
		{[]string{"tried to start delayed item"}, "环境的软件包下载程序反复重试，未能完成安装", "请使用包含 APT 修复的 CCBox 构建后继续安装；仍失败时导出诊断包。"},
	} {
		for _, pattern := range rule.patterns {
			if strings.Contains(lower, pattern) {
				return usererror.New(action, rule.reason, rule.next, err)
			}
		}
	}
	if action == "启动 Linux 基础环境" {
		var reason string
		switch {
		case strings.Contains(lower, "cloud-init did not report completion"):
			reason = "Linux 客机未报告初始化完成"
		case strings.Contains(lower, "host agent process has exited"),
			strings.Contains(lower, "exiting, status={running:false degraded:false exiting:true"):
			reason = "虚拟机后台在环境就绪前退出"
		case strings.Contains(lower, "failed to read hostagent startup marker"):
			reason = "无法读取虚拟机后台的启动状态"
		case strings.Contains(lower, "hostagent (") && strings.Contains(lower, "did not start up in "),
			strings.Contains(lower, "did not receive an event with the `running` status"):
			reason = "等待虚拟机就绪超时"
		}
		if reason != "" {
			return usererror.New(action, reason, "请打开“操作详情”查看启动记录。若继续安装仍失败，可从安装页底部的“日志与诊断”导出诊断包。", err)
		}
	}
	return usererror.Wrap(action, err, "打开“操作详情”查看最后的错误；仍无法判断时，"+failureHelp)
}

func serviceHTTPFailure(action string, status int) error {
	reason, next := fmt.Sprintf("服务返回 HTTP %d，尚未取得可识别的具体原因", status), failureHelp
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		reason, next = "服务拒绝了这次连接的授权", "请重新连接当前环境；若仍出现，更新环境组件后再试。"
	case http.StatusNotFound, http.StatusGone:
		reason, next = "目标窗口、文件或服务接口已不存在", "请重新打开目标窗口或重新选择文件；已有环境较旧时，先更新环境组件。"
	case http.StatusConflict:
		reason, next = "目标状态已变化，或另一个操作尚未结束", "请确认当前页面与目标文件，再重新发起这次操作。"
	case http.StatusRequestEntityTooLarge:
		reason, next = "文件或请求内容超过服务允许的大小", "请缩小文件或分批处理，再重新发起这次操作。"
	case http.StatusTooManyRequests:
		reason, next = "服务暂时限制了请求次数", "请等待片刻后重试，避免连续点击。"
	case http.StatusBadGateway, http.StatusServiceUnavailable:
		reason, next = "环境内的服务尚未就绪或已停止响应", "请先确认环境已启动；等待后仍无法连接时，查看环境设置中的组件状态。"
	case http.StatusGatewayTimeout:
		reason, next = "等待环境内服务响应超时", "请检查环境负载并稍后再试；持续超时则导出诊断包。"
	}
	return usererror.New(action, reason, next, nil)
}

func fileServiceFailure(status int, data []byte) error {
	known := map[string]string{
		"上传窗口已关闭，请重新选择文件":         "上传窗口已关闭。请重新点击应用内的上传按钮，再选择文件。",
		"原文件窗口已关闭":                "原文件窗口已关闭。请在接收文件的应用中重新打开文件窗口。",
		"请先完成已打开的文件窗口":            "另一个文件窗口尚未处理。请先完成或关闭该窗口，再重新选择文件。",
		"每个文件不能超过 2 GB":           "单个文件超过 2 GB 上限。请缩小文件后重新上传。",
		"项目文件夹尚未连接，请重新打开项目":       "项目文件夹尚未连接。请先在 CCBox 中重新打开该项目，再选择目录。",
		"目标没有接收文件，请点击支持附件的输入框后重试": "目标没有接收文件。请先点击应用内支持附件的输入框，再重新选择文件。",
		"上传已取消":                   "上传已被取消。需要继续时，请重新选择文件。",
		"当前窗口没有请求文件夹":             "当前窗口需要选择文件，不能接收文件夹。请按应用的窗口提示重新选择。",
		"文件夹正在交给应用":               "文件夹仍在传给应用。请等待当前操作结束后再选择。",
		"文件位置无法读取":                "接收文件的应用无法读取该位置。请确认项目目录已连接，并重新选择。",
		"下载服务不可用":                 "环境内的下载服务尚未就绪。请重新打开应用；旧环境请先更新环境组件。",
		"文件请求过大":                  "这次文件请求超过服务允许的大小。请减少一次传递的文件数量。",
		"请选择项目文件夹":                "当前操作需要一个已连接的项目文件夹。请先在 CCBox 中打开项目，再重新选择目录。",
	}
	if reason := known[strings.TrimSpace(string(data))]; reason != "" {
		return fmt.Errorf("传递文件失败：%s", reason)
	}
	return serviceHTTPFailure("传递文件", status)
}

func browserOperation(path string) string {
	switch path {
	case "/navigate":
		return "打开网页"
	case "/reload":
		return "刷新网页"
	case "/audit":
		return "读取浏览器检测结果"
	case "/tabs":
		return "读取浏览器标签页"
	case "/paste-image":
		return "粘贴图片"
	case "/editor-restart":
		return "打开编辑器"
	case "/extensions":
		return "读取浏览器扩展"
	default:
		return "执行浏览器操作"
	}
}

type failureOutput struct {
	mu   sync.Mutex
	tail []byte
}

func (b *failureOutput) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(data)
	if len(data) > 8192 {
		data = data[len(data)-8192:]
	}
	b.tail = append(b.tail, data...)
	if len(b.tail) > 8192 {
		b.tail = b.tail[len(b.tail)-8192:]
	}
	return n, nil
}
func (b *failureOutput) String() string { b.mu.Lock(); defer b.mu.Unlock(); return string(b.tail) }
func (b *failureOutput) writer(dst io.Writer) io.Writer {
	if dst == nil {
		return b
	}
	return io.MultiWriter(dst, b)
}

// Classify only known host diagnostics, never arbitrary log lines or URLs.
func hostStartRecovery(message string) string {
	lower := strings.ToLower(message)
	matches := func(patterns ...string) bool {
		for _, pattern := range patterns {
			if strings.Contains(lower, pattern) {
				return true
			}
		}
		return false
	}
	switch {
	case matches("no space left on device", "not enough space on the disk", "磁盘空间不足", "存储空间不足"):
		return "disk"
	case matches("cannot allocate memory", "failed to allocate memory", "cannot set up guest memory", "paging file is too small", "页面文件太小", "虚拟机内存分配失败"):
		return "memory"
	case matches(
		"whpx: failed", "whpx: error", "whpx: cannot", "whpx: could not", "failed to initialize whpx", "could not initialize whpx",
		"failed to initialize kvm", "could not access kvm", "kvm_create_vm failed", "/dev/kvm: permission denied", "kvm: permission denied",
		"hvf: failed", "failed to initialize hvf", "hv_vm_create failed", "虚拟化后端初始化失败", "could not use the windows hypervisor",
		"windows 虚拟化尚未就绪", "无法查询 windows 虚拟化状态", "请启用 windows hypervisor platform",
		"wsl1 无法运行虚拟机", "wsl2 未开放嵌套虚拟化", "当前用户没有 kvm 读写权限", "未找到 kvm 设备",
	):
		return "virtualization"
	}
	return ""
}
