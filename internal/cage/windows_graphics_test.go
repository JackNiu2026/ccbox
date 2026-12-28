package cage

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/sylvinus/agent-vm/internal/guestprofile"
)

func TestWindowsDisplayProvision(t *testing.T) {
	cfg := DefaultConfig()
	const provision = "ccbox_prepare_graphics"
	for _, script := range []string{GuestSetup, cfg.StartScript(), cfg.ResumeScript(), ToolsUpdateScript()} {
		if strings.Contains(script, provision) || strings.Contains(script, "linux-image-amd64") {
			t.Fatal("graphics provisioning must only run when preparing a new Windows base")
		}
	}
	script := cfg.SetupScript()
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		if strings.Contains(script, provision) {
			t.Fatal("unexpected Windows graphics packages")
		}
		return
	}
	for _, want := range []string{provision, "linux-image-amd64", "seatd sway", "libgl1-mesa-dri", "tigervnc-scraping-server", "--no-remove", "offline-v1", "components.json", "qemu_fw_cfg"} {
		if !strings.Contains(script, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(script, "@CCBOX_GPU_PACKAGES@") {
		t.Fatal("missing package list")
	}
	for _, opt := range []guestprofile.Options{{GraphicsBackend: "software"}, {WebGL: "disabled"}} {
		p, err := guestprofile.New(opt)
		if err != nil {
			t.Fatal(err)
		}
		cfg.GuestProfile = p
		if strings.Contains(cfg.SetupScript(), provision) || strings.Contains(cfg.ResumeScript(), "ccbox-display-runtime") {
			t.Fatal("overrode saved graphics preference")
		}
	}
}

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
