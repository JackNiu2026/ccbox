package host

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

var performanceInfo = windows.NewLazySystemDLL("psapi.dll").NewProc("GetPerformanceInfo")

// WindowsCommitAvailable measures system-wide commit, including the page
// file. It is advisory: a missing sample must never prevent an existing boot.
func WindowsCommitAvailable() (uint64, bool) {
	var info struct {
		Size                              uint32
		Total, Limit, Peak                uintptr
		Physical, Available, Cache        uintptr
		Kernel, Paged, NonPaged, PageSize uintptr
		Handles, Processes, Threads       uint32
	}
	info.Size = uint32(unsafe.Sizeof(info))
	if performanceInfo.Find() != nil {
		return 0, false
	}
	if ok, _, _ := performanceInfo.Call(uintptr(unsafe.Pointer(&info)), uintptr(info.Size)); ok == 0 {
		return 0, false
	}
	return commitHeadroom(uint64(info.Limit), uint64(info.Total), uint64(info.PageSize))
}
func commitHeadroom(limit, total, page uint64) (uint64, bool) {
	if page == 0 || limit == 0 || total > limit || limit-total > ^uint64(0)/page {
		return 0, false
	}
	return (limit - total) * page, true
}
