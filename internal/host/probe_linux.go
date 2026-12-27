package host

import (
	"context"
	"golang.org/x/sys/unix"
)

// KVM_CREATE_VM creates an anonymous VM without vCPUs or memory slots.
// Closing the descriptor releases it. No guest or disk is opened.
func probeNativePlatform(ctx context.Context) VirtualizationReport {
	if ctx.Err() != nil {
		return platformProbeReport("KVM", "检测已取消，请重新检测。")
	}
	fd, err := unix.Open("/dev/kvm", unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		return platformProbeReport("KVM", err.Error())
	}
	defer unix.Close(fd)
	const kvmCreateVM = 0xae01 // _IO(KVMIO, 0x01), default machine type
	vm, err := unix.IoctlRetInt(fd, kvmCreateVM)
	if err != nil {
		return platformProbeReport("KVM", "KVM_CREATE_VM: "+err.Error())
	}
	unix.Close(vm)
	return readyReport()
}
