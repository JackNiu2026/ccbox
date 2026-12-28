package workbench

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/sylvinus/agent-vm/internal/cage"
)

func (s *Server) supportsBrowserDisplay(local bool) bool {
	return runtime.GOOS == "windows" && runtime.GOARCH == "amd64" && local && s.windowsGuest == nil && s.macosGuest == nil
}

// Observe only the browser display service. A separate desktop can run
// Xtigervnc at the same time as the GPU-backed browser's X0tigervnc mirror.
const browserDisplayProbe = `
display= mirror= wayland= compositor=
while read -r pid; do
  name=$(cat "/proc/$pid/comm" 2>/dev/null) || continue
  case "$name" in
    Xtigervnc) display=vnc ;;
    X0tigervnc) mirror=yes ;;
    Xwayland) wayland=yes ;;
    sway) compositor=yes ;;
  esac
done < /sys/fs/cgroup/system.slice/cage-display.service/cgroup.procs
if [[ $mirror && $wayland && $compositor && ! $display ]]; then
  echo gpu
elif [[ $display != vnc ]]; then
  echo unknown
elif [[ ! -d /sys/module/virtio_gpu ]] && ! /sbin/modinfo virtio_gpu >/dev/null 2>&1; then
  echo driver
elif [[ ! -x /usr/bin/sway || ! -x /usr/bin/Xwayland || ! -x /usr/bin/X0tigervnc || ! -x /usr/bin/seatd ]]; then
  echo components
elif [[ ! -d /sys/firmware/qemu_fw_cfg/by_name/opt/org.ccbox/display ]]; then
  echo host
elif ! compgen -G '/dev/dri/renderD*' >/dev/null; then
  echo device
else
  echo startup
fi
`

type browserDisplayView struct {
	Mode   string `json:"mode"`
	Reason string `json:"reason,omitempty"`
}

func observedBrowserDisplay(result string, vncOnly, previousFailure bool) browserDisplayView {
	switch result {
	case "gpu", "unknown":
		return browserDisplayView{Mode: result}
	case "driver", "components", "host", "device", "startup":
		if vncOnly {
			result = "forced"
		} else if previousFailure && result == "host" {
			result = "previous_failure"
		}
		return browserDisplayView{Mode: "vnc", Reason: result}
	default:
		return browserDisplayView{Mode: "unknown"}
	}
}

func (s *Server) browserDisplayStatus(w http.ResponseWriter, r *http.Request) {
	if !s.supportsBrowserDisplay(s.localVMStorage()) {
		http.NotFound(w, r)
		return
	}
	s.mu.Lock()
	ready := s.ready
	s.mu.Unlock()
	if !ready {
		jsonReply(w, browserDisplayView{Mode: "inactive"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	data, err := s.guestQuick(ctx, browserDisplayProbe)
	if err != nil {
		jsonReply(w, browserDisplayView{Mode: "unknown"})
		return
	}
	dir := s.instanceDir()
	status, readErr := cage.ReadResourceStatus(dir)
	_, markerErr := os.Lstat(filepath.Join(dir, "ccbox-gpu-failed"))
	jsonReply(w, observedBrowserDisplay(strings.TrimSpace(string(data)), readErr == nil && status.VNCOnly, markerErr == nil))
}
