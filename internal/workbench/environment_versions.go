package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/host"
	"github.com/sylvinus/agent-vm/internal/managedproxy"
)

var errGuestUpdateRequired = errors.New("环境组件需要更新，请先保存浏览器和编辑器中的修改。工作台终端与磁盘保留，编辑器内终端可能结束。")
var errGuestMaintenanceInterrupted = fmt.Errorf("环境组件更新中断，请在设置中恢复组件维护；外网保持关闭：%w", errGuestUpdateRequired)

const guestConnectionSnapshot = `sudo cat /etc/claude-cage/browser-control.json; printf '\n'; cat "$HOME/.config/claude-cage/browser-password"; printf '\n'; if sudo test -e /etc/claude-cage/components.updating; then printf '{"updating":true}'; elif sudo test -f /etc/claude-cage/components.json; then sudo cat /etc/claude-cage/components.json; else printf 'null'; fi; if sudo test -e /etc/claude-cage/components.updating; then printf '\nupdating'; fi`

func parseGuestConnection(data []byte) (guestCredentials, *cage.GuestManifest, error) {
	lines := strings.SplitN(strings.TrimSpace(string(data)), "\n", 3)
	var credentials guestCredentials
	if len(lines) != 3 || json.Unmarshal([]byte(lines[0]), &credentials) != nil || credentials.Token == "" || strings.TrimSpace(lines[1]) == "" {
		return credentials, nil, fmt.Errorf("浏览器控制服务未完成初始化：%w", errGuestUpdateRequired)
	}
	credentials.VNCPassword = strings.TrimSpace(lines[1])
	var manifest *cage.GuestManifest
	dataLine, _, updating := strings.Cut(lines[2], "\nupdating")
	if json.Unmarshal([]byte(dataLine), &manifest) != nil || manifest == nil {
		return credentials, manifest, errGuestUpdateRequired
	}
	manifest.Updating = manifest.Updating || updating
	if manifest.Updating {
		return credentials, manifest, errGuestMaintenanceInterrupted
	}
	if !manifest.CanAttach() {
		return credentials, manifest, errGuestUpdateRequired
	}
	return credentials, manifest, nil
}

type componentVersions struct {
	Status         string              `json:"status"`
	UpdateRequired bool                `json:"update_required"`
	Required       cage.GuestManifest  `json:"required"`
	Current        *cage.GuestManifest `json:"current"`
}
type toolVersion struct {
	Current  string `json:"current"`
	Required string `json:"required"`
}

// Version commands run only for this explicit request, never in status polling.
func (s *Server) environmentVersions(w http.ResponseWriter, r *http.Request) {
	if s.macosGuest != nil || s.windowsGuest != nil {
		s.nativeEnvironmentVersions(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	s.mu.Lock()
	generation := s.guestUpdateGeneration
	browserToken := s.credentials.Token
	s.mu.Unlock()
	running := s.vmRunning()
	components := componentVersions{Status: "stopped", Required: cage.RequiredGuestManifest()}
	tools := map[string]toolVersion{}
	for name, required := range cage.RequiredToolVersions() {
		tools[name] = toolVersion{Required: required}
	}
	var detail string
	if running {
		data, err := s.guest(ctx, `python3 - <<'CAGE_VERSIONS'
import json,subprocess,os
from pathlib import Path
p=Path('/etc/claude-cage/components.json')
try: manifest=json.loads(p.read_text())
except (OSError,ValueError): manifest=None
if p.with_suffix('.updating').exists():
 manifest=manifest if isinstance(manifest,dict) else {}
 manifest['updating']=True
versions={}
env={**os.environ,'DISABLE_AUTOUPDATER':'1','PATH':str(Path.home()/'.local/bin')+':'+os.environ.get('PATH','')}
browser='/usr/local/lib/workbench-browser/chromium'
if not os.path.isfile(browser): browser='/usr/bin/chromium'
for name,args in {'chromium':[browser,'--version'],'code_server':['code-server','--version'],'claude':['claude','--version'],'gh':['gh','--version'],'git':['git','--version'],'mise':[str(Path.home()/'.local/bin/mise'),'--version']}.items():
 try:
  result=subprocess.run(args,env=env,capture_output=True,text=True,timeout=4)
  versions[name]=result.stdout.strip().splitlines()[0][:200] if result.returncode==0 and result.stdout.strip() else ''
 except (OSError,subprocess.TimeoutExpired): versions[name]=''
print(json.dumps({'manifest':manifest,'tools':versions}))
CAGE_VERSIONS`)
		var snapshot struct {
			Manifest *cage.GuestManifest `json:"manifest"`
			Tools    map[string]string   `json:"tools"`
		}
		if err != nil || json.Unmarshal(data, &snapshot) != nil {
			components.Status = "unknown"
			detail = "环境版本暂时无法读取，请恢复连接后重试。"
		} else {
			components.Current = snapshot.Manifest
			components.UpdateRequired = snapshot.Manifest == nil || !snapshot.Manifest.Current()
			components.Status = "current"
			if components.UpdateRequired {
				components.Status = "update_required"
				if snapshot.Manifest != nil && snapshot.Manifest.CanAttach() {
					components.Status = "update_available"
					if s.liveBrowserRuntime(ctx, snapshot.Manifest, browserToken) {
						components.Status = "browser_synced"
					}
				}
			}
			if snapshot.Manifest != nil && snapshot.Manifest.Updating {
				detail = errGuestMaintenanceInterrupted.Error()
			}
			if components.Status == "update_required" {
				message := errGuestUpdateRequired.Error()
				if detail != "" {
					message = detail
				}
				s.noteGuestUpdateRequired(generation, message)
			}
			for name, current := range snapshot.Tools {
				entry := tools[name]
				entry.Current = current
				tools[name] = entry
			}
		}
	}
	var proxy struct {
		Version string `json:"version"`
	}
	_ = managedproxy.API(ctx, s.profile, "GET", "/version", nil, &proxy)
	requiredProxy := ""
	if core, err := managedproxy.CorePath(); err == nil {
		probeCtx, done := context.WithTimeout(ctx, 2*time.Second)
		cmd := exec.CommandContext(probeCtx, core, "-v")
		host.HideCommandWindow(cmd)
		b, e := cmd.Output()
		done()
		if e == nil {
			fields := strings.Fields(strings.SplitN(string(b), "\n", 2)[0])
			if len(fields) >= 3 && fields[0] == "Mihomo" {
				requiredProxy = fields[2]
			}
		}
	}
	tools["proxy"] = toolVersion{Current: proxy.Version, Required: requiredProxy}
	s.mu.Lock()
	busy := s.jobs.snapshot().Running
	allowed := s.toolsNetworkAllowedLocked()
	identity := s.identity
	s.mu.Unlock()
	jsonReply(w, map[string]any{"vm_running": running, "busy": busy, "components": components, "controller": identity, "tools": tools, "tools_update_allowed": allowed && components.Current != nil && components.Current.CanUpdateTools() && !busy, "error": detail})
}

// Callers hold s.mu. An older version query must not override an attach,
// stop, or explicit maintenance result.
func (s *Server) setGuestUpdateLocked(required bool, message string) {
	s.guestUpdateRequired = required
	s.guestUpdateError = message
	s.guestUpdateGeneration++
}

func (s *Server) noteGuestUpdateRequired(generation uint64, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.guestUpdateGeneration != generation || s.guestUpdateRequired || s.closing || s.jobs.snapshot().Running {
		return
	}
	s.setGuestUpdateLocked(true, message)
}

func (s *Server) updateEnvironment(w http.ResponseWriter, r *http.Request) {
	if err := s.nativeMaintenancePreflight(); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	s.launch(w, "environment-update", s.synchronizeEnvironment)
}
func (s *Server) updateEnvironmentTools(w http.ResponseWriter, r *http.Request) {
	if err := s.nativeMaintenancePreflight(); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	s.launch(w, "environment-tools", s.upgradeEnvironmentTools)
}

func (s *Server) synchronizeEnvironment() error {
	if s.macosGuest != nil || s.windowsGuest != nil {
		return s.maintainNativeComponents(false)
	}
	if !s.vmRunning() {
		return errors.New("请先启动 CCBox 环境。")
	}
	if err := s.closeProxyGate("正在更新环境组件，外网暂时关闭"); err != nil {
		return err
	}
	// Publish the new guest-only binary before runCage restarts its controller;
	// otherwise updated JavaScript would keep talking to the old protocol.
	if err := s.refreshInstalledTailnet(); err != nil {
		return err
	}
	s.mu.Lock()
	s.ready = false
	s.setGuestUpdateLocked(true, "环境组件更新尚未完成，请等待结果；失败时可以重试。")
	s.mu.Unlock()
	s.setMessage("正在重启浏览器与编辑器组件，工作台终端保持运行…")
	if err := s.runCage("update-components"); err != nil {
		return err
	}
	if err := s.attach(); err != nil {
		return err
	}
	s.mu.Lock()
	paused := s.networkPaused
	s.mu.Unlock()
	if paused {
		return nil
	}
	return s.runSafetyCheck()
}

func (s *Server) toolsNetworkAllowedLocked() bool {
	return !s.closing
}
func (s *Server) upgradeEnvironmentTools() error {
	if s.macosGuest != nil || s.windowsGuest != nil {
		return s.maintainNativeComponents(true)
	}
	if !s.vmRunning() {
		return errors.New("请先启动 CCBox 环境。")
	}
	s.mu.Lock()
	allowed := s.toolsNetworkAllowedLocked()
	manifest := s.guestManifest
	updateRequired := s.guestUpdateRequired
	s.mu.Unlock()
	if !allowed {
		return errors.New("工作台正在退出，请稍后重试工具更新。")
	}
	if updateRequired || manifest == nil || !manifest.CanUpdateTools() {
		return errGuestUpdateRequired
	}
	monitorContext, stopMonitor := context.WithCancel(s.operationContext())
	monitorDone := make(chan struct{})
	go func() {
		defer close(monitorDone)
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-monitorContext.Done():
				return
			case <-ticker.C:
				s.monitorSafety()
			}
		}
	}()
	finishMonitor := func() {
		stopMonitor()
		s.mu.Lock()
		if s.monitorCancel != nil {
			s.monitorCancel()
		}
		s.mu.Unlock()
		<-monitorDone
	}
	s.setMessage("正在更新 Chromium、编辑器和开发工具，工作台终端与磁盘保持运行…")
	err := s.runCage("update-tools")
	finishMonitor()
	if err != nil {
		return err
	}
	return s.synchronizeEnvironment()
}
