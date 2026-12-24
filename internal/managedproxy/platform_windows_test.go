package managedproxy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestStopWindowsCoreAfterRelocation(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	core := filepath.Join(filepath.Dir(exe), "mihomo.exe")
	if err := os.WriteFile(core, []byte("placeholder"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(core) })
	image, created, err := identifyCore(windows.CurrentProcess())
	if err != nil {
		t.Fatal(err)
	}
	const previous = `E:\ccBox\resources\mihomo.exe`
	for _, tc := range []struct {
		name   string
		record windowsCoreRecord
		live   bool
	}{
		{"gone", windowsCoreRecord{PID: ^uint32(0), Executable: previous, Created: 1}, false},
		{"reused", windowsCoreRecord{PID: uint32(os.Getpid()), Executable: previous, Created: 1}, false},
		{"live foreign installation", windowsCoreRecord{PID: uint32(os.Getpid()), Executable: image, Created: created}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			profile := t.TempDir()
			path := windowsCoreRecordPath(profile)
			b, _ := json.Marshal(tc.record)
			if err := Write(path, b); err != nil {
				t.Fatal(err)
			}
			err := stopWindowsCore(profile)
			if tc.live {
				if err == nil || !strings.Contains(err.Error(), "不属于当前安装目录") {
					t.Fatalf("live foreign process must block startup: %v", err)
				}
				if got, err := os.ReadFile(path); err != nil || string(got) != string(b) {
					t.Fatal("live process record changed")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				t.Fatal("stale record survived relocation")
			}
			if err := stopWindowsCore(profile); err != nil {
				t.Fatalf("retry failed: %v", err)
			}
		})
	}
}

// A PID reused after a reboot must neither be terminated nor block startup.
func TestStopWindowsCoreForgetsReusedPID(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	core := filepath.Join(filepath.Dir(exe), "mihomo.exe")
	if err := os.WriteFile(core, []byte("placeholder"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(core) })
	for name, pid := range map[string]uint32{"same user": uint32(os.Getpid()), "system": 4} {
		t.Run(name, func(t *testing.T) {
			profile := t.TempDir()
			b, _ := json.Marshal(windowsCoreRecord{PID: pid, Executable: core, Created: 1})
			if err := Write(windowsCoreRecordPath(profile), b); err != nil {
				t.Fatal(err)
			}
			if err := stopWindowsCore(profile); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(windowsCoreRecordPath(profile)); !os.IsNotExist(err) {
				t.Fatal("stale core record was kept")
			}
		})
	}
}
