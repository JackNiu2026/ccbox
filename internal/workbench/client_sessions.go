package workbench

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"al.essio.dev/pkg/shellescape"
)

//go:embed client-app-session.sh
var aiSessionScript string

type aiOpenRequest struct {
	ProfileID         string `json:"profileId"`
	RequestID         string `json:"requestId"`
	ExpectedSessionID string `json:"expectedSessionId"`
	ConfirmSwitch     bool   `json:"confirmSwitch"`
}

func (in aiOpenRequest) decide(c aiClient, idx aiIndex) (reuse bool, err error) {
	p := idx.find(in.ProfileID)
	if !c.Installed || c.External || p == nil || p.Archived || p.Provider != c.Provider {
		return false, errAIConflict
	}
	if c.Session == nil {
		if in.ConfirmSwitch || in.ExpectedSessionID != "" {
			return false, errAIConflict
		}
		return false, nil
	}
	if c.Session.ProfileID == in.ProfileID {
		return true, nil
	}
	if !in.ConfirmSwitch || in.ExpectedSessionID != c.Session.ID {
		return false, errAIConflict
	}
	return false, nil
}

func aiRuntime(sid string) string            { return "/run/ccbox-ai-" + sid }
func aiDescription(session aiSession) string { return "CCBox:" + session.ID + ":" + session.ProfileID }
func aiGuard(provider string, session aiSession) string {
	return "test \"$(systemctl show ccbox-ai-" + provider + ".service -p Description --value)\" = " + aiDescription(session) + " || exit 1\n"
}

func (s *Server) stopAI(ctx context.Context, c aiClient) error {
	s.endAILogin(c.Session.ID)
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	unit := "ccbox-ai-" + c.Provider + ".service"
	_, err := s.guest(ctx, aiGuard(c.Provider, *c.Session)+"sudo -n systemctl stop "+unit+" && test ! -e "+aiRuntime(c.Session.ID))
	if err != nil {
		return errors.New("未确认原会话已完全停止，请刷新后重试")
	}
	return nil
}

func (s *Server) aiOpen(w http.ResponseWriter, r *http.Request) {
	var in aiOpenRequest
	if !readJSON(w, r, &in) {
		return
	}
	if !aiRequestID.MatchString(in.RequestID) || !aiID.MatchString(in.ProfileID) || in.ExpectedSessionID != "" && !aiID.MatchString(in.ExpectedSessionID) {
		http.Error(w, "客户端请求格式无效", 400)
		return
	}
	provider := r.PathValue("provider")
	s.launchAI(w, r, "ai-client-open", in.RequestID, in, func(ctx, epoch context.Context) error {
		s.aiClients.display.Lock()
		defer s.aiClients.display.Unlock()
		idx, err := loadAIIndex(s.profile)
		if err != nil {
			return err
		}
		states, err := s.aiSnapshot(ctx)
		if err != nil {
			return err
		}
		current := states[provider]
		if reuse, err := in.decide(current, idx); err != nil || reuse {
			return err
		}
		if current.Session != nil {
			s.setMessage("正在等待原客户端退出…")
			if err = s.stopAI(ctx, current); err != nil {
				return err
			}
			if epoch.Err() != nil || !s.phoneSurfaceNetwork(ctx) {
				return errors.New("授权已变化，请重新打开原资料")
			}
		}
		s.setMessage("正在启动独立的客户端会话…")
		session := aiSession{randomToken()[:24], in.ProfileID}
		if err = s.startAI(ctx, provider, session); err != nil {
			return err
		}
		states, err = s.aiSnapshot(ctx)
		if err != nil || states[provider].Session == nil || *states[provider].Session != session {
			return errAIProbe
		}
		if idx.Last == nil {
			idx.Last = map[string]string{}
		}
		idx.Last[provider] = session.ProfileID
		idx.Revision++
		if !idx.valid() || writePrivate(filepath.Join(s.profile, aiProfileFile), idx) != nil {
			return errors.New("应用已启动，但未保存上次使用的资料")
		}
		return nil
	})
}

// The transient service owns the X server, app, browser, and secret service.
// Private runtime paths are never reused, even after reopening the same profile.
func aiStartCommand(provider string, session aiSession) string {
	unit := "ccbox-ai-" + provider
	runtime := aiRuntime(session.ID)
	pkg := "chatgpt"
	if provider == "antigravity" {
		pkg = "antigravity-app"
	}
	payload := base64.StdEncoding.EncodeToString([]byte(strings.ReplaceAll(aiSessionScript, "\r\n", "\n")))
	runner := "set -eu; umask 077; echo " + payload + " | base64 -d > " + runtime + "/session; exec /bin/bash " + runtime + "/session " + provider + " " + session.ProfileID + " " + session.ID
	return fmt.Sprintf(`set -eu
unit=%s.service
rt=%s
pkg=%s
test -x /usr/bin/"$pkg"
test "$(dpkg-query -W -f='${Status}' "$pkg")" = "install ok installed"
dpkg-query -L "$pkg" | grep -Fx "/usr/bin/$pkg" >/dev/null || dpkg-query -L "$pkg" | grep -Fx "$(realpath -e "/usr/bin/$pkg")" >/dev/null
for cmd in xauth xdpyinfo xprop xrandr Xtigervnc tigervncpasswd dbus-run-session gnome-keyring-daemon gdbus xdg-mime openbox socat; do command -v "$cmd" >/dev/null; done
test -x /usr/bin/chromium
test -x /usr/local/bin/cage-input-session
marker=/var/lib/ccbox-clients/%s
test -f "$marker" || test -f "$marker.pending"
sudo -n systemd-run --quiet --collect --no-block --unit="$unit" --description=%s \
 --service-type=notify --property=NotifyAccess=all --property=TimeoutStartSec=60 --property=TimeoutStopSec=25 \
 --property=KillMode=control-group --property=User="$(id -un)" --property=RuntimeDirectory="${rt#/run/}" \
 --property=RuntimeDirectoryMode=0700 --property=StandardOutput=null --property=StandardError=null \
 --setenv=HOME="$HOME" --setenv=XDG_RUNTIME_DIR="$rt" /bin/bash -c %s
trap 'if [ "$(systemctl show "$unit" -p Description --value)" = %s ]; then sudo -n systemctl stop "$unit" || :; fi' EXIT
for i in $(seq 1 200); do
  if [ -p "$rt/unlock" ]; then break; fi
  sleep .1
done
test -p "$rt/unlock"
timeout 10 sh -c 'cat > "$1/unlock"' sh "$rt"
for i in $(seq 1 330); do
  if systemctl is-active --quiet "$unit" && test -S "$rt/vnc.sock" && test -e "$rt/ready"; then trap - EXIT; exit 0; fi
  sleep .1
done
exit 1`, unit, runtime, pkg, provider, aiDescription(session), shellescape.Quote(runner), aiDescription(session))
}

func (s *Server) startAI(ctx context.Context, provider string, session aiSession) error {
	key, err := s.account.desktopKey()
	if err != nil {
		return err
	}
	defer clear(key)
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte("ccbox-client-keyring/v1/" + provider + "/" + session.ProfileID))
	secret := base64.RawStdEncoding.AppendEncode(nil, mac.Sum(nil))
	defer clear(secret)
	ctx, cancel := context.WithTimeout(ctx, 70*time.Second)
	defer cancel()
	cmd := s.sshCommand(ctx, "-T", s.sshTarget(), "--", "exec /bin/bash -c "+shellescape.Quote(aiStartCommand(provider, session)))
	cmd.Stdin = bytes.NewReader(secret)
	if err = cmd.Run(); err != nil {
		return errors.New("客户端启动失败，请检查客机组件或密钥环。原资料已保留，可重新打开")
	}
	return nil
}
