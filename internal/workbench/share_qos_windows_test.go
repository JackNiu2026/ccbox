package workbench

import (
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"unsafe"
)

// Windows 11 throttles ssh.exe, a background process without a window, and
// with it every read of a shared file, unless the process is opted out.
func TestWindowsProjectShareProcessIsNotThrottled(t *testing.T) {
	// Stands in for ssh.exe: it waits for input and prints nothing until that ends.
	cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "sort.exe"))
	share, err := startProjectTransport(cmd, t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer share.close()
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(cmd.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	// PROCESS_POWER_THROTTLING_STATE, queried as ProcessPowerThrottling (4).
	state := struct{ Version, ControlMask, StateMask uint32 }{Version: 1}
	query := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetProcessInformation")
	if err := query.Find(); err != nil {
		t.Skip(err)
	}
	if ok, _, err := query.Call(uintptr(h), 4, uintptr(unsafe.Pointer(&state)), unsafe.Sizeof(state)); ok == 0 {
		if err == windows.ERROR_NOT_SUPPORTED || err == windows.ERROR_INVALID_PARAMETER {
			t.Skipf("this Windows cannot report power throttling: %v", err)
		}
		t.Fatalf("GetProcessInformation: %v", err)
	}
	const executionSpeed = 0x1
	if state.ControlMask&executionSpeed == 0 || state.StateMask&executionSpeed != 0 {
		t.Fatalf("the share's ssh process can be throttled: control %#x, state %#x", state.ControlMask, state.StateMask)
	}
}
