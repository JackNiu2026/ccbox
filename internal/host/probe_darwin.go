package host

import (
	"context"
	"golang.org/x/sys/unix"
)

// Only the signed VM process can exercise its own Hypervisor entitlement.
func probeNativePlatform(context.Context) VirtualizationReport {
	supported, err := unix.SysctlUint32("kern.hv_support")
	if err != nil {
		report := readyReport()
		report.Warnings = []string{"未能读取 Mac 虚拟化能力，将在启动虚拟机时再次检查。"}
		return report
	}
	if supported == 0 {
		return platformProbeReport("HVF", "系统报告 kern.hv_support = 0。")
	}
	return readyReport()
}
