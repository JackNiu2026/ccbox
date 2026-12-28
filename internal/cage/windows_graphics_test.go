package cage

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func TestWindowsDisplayRuntime(t *testing.T) {
	cfg := DefaultConfig()
	for _, body := range []string{cfg.ResumeScript(), cfg.StartScript()} {
		marker := strings.Index(body, "/sys/firmware/qemu_fw_cfg/by_name/opt/org.ccbox/display/raw")
		if runtime.GOOS != "windows" {
			if marker >= 0 {
				t.Fatal("graphics prelude on unrelated host")
			}
			continue
		}
		if marker < 0 || !strings.Contains(body[marker:], "cage-display cage-window-manager cage-browser") {
			t.Fatal("missing boot-scoped guest display selection")
		}
		if _, err := exec.LookPath("bash"); err == nil {
			c := exec.Command("bash", "-n")
			c.Stdin = strings.NewReader(body)
			if out, err := c.CombinedOutput(); err != nil {
				t.Fatalf("%s %v", out, err)
			}
		}
	}
	if len(cfg.ResumeScript()) > 23000 {
		t.Fatal("resume command risks exceeding the Windows process argument limit")
	}
	if strings.Contains(componentStartScript(), "ccbox-display-runtime") {
		t.Fatal("display selection must not change guest maintenance identity")
	}
}
