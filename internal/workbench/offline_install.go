package workbench

import (
	"bytes"
	"context"
	"strings"
	"time"

	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/diagnostics"
)

const pendingSuffix = "\nccbox-claude-pending"
const checkPendingCLI = `; if test -f /usr/local/share/ccbox/offline-v1 && test -f "$HOME/.config/claude-cage/claude-pending"; then printf '\nccbox-claude-pending'; fi`

func splitPendingCLI(data []byte) ([]byte, bool) {
	if !bytes.HasSuffix(data, []byte(pendingSuffix)) {
		return data, false
	}
	return data[:len(data)-len(pendingSuffix)], true
}

// Called with mu held. Only an initial offline setup can opt in. A regular
// launch or host upgrade must not install or upgrade tools in an old guest.
func (s *Server) schedulePendingCLILocked(state cage.GateStatus) {
	if !s.pendingCLI || !s.ready || s.closing || s.networkPaused || s.windowsGuest != nil || s.macosGuest != nil ||
		state.RunID == "" || state.Mode != cage.GateOpen || !state.PolicyVerified || state.Report == nil ||
		state.Report.Authorizes(state.RunID, state.Configuration, time.Now()) != nil || s.cliInstallRun == state.RunID {
		return
	}
	s.cliInstallRun = state.RunID
	ctx, cancel := context.WithTimeout(s.lifetimeContextLocked(), 10*time.Minute)
	s.activities.Add(1)
	go func() {
		defer s.activities.Done()
		defer cancel()
		// Use the guest's ordinary, gated route. Never open the maintenance
		// proxy, copy a host credential or grant the installer root access.
		cmd := s.sshCommand(ctx, "-T", s.sshTarget(), "--", "exec timeout 540 /bin/bash --noprofile --norc -s")
		cmd.Stdin = strings.NewReader("set -euo pipefail\n" + cage.ToolInstallPrelude() + "\n" + pendingInstall)
		if err := cmd.Run(); err != nil && ctx.Err() == nil {
			diagnostics.Log("warn", "guest-tools", "Claude Code installation deferred. Retry at next start or via update-tools.")
		}
	}()
}

const pendingInstall = `
marker="$HOME/.config/claude-cage/claude-pending"
[[ -f /usr/local/share/ccbox/offline-v1 && -f "$marker" ]] || exit 0
exec 8<"$marker"
flock -n 8 || exit 0
export PATH="$HOME/.local/bin:$PATH"
for wait in 0 15 60; do
  sleep "$wait"
  [[ -f "$marker" ]] || exit 0
  if [[ -x "$HOME/.local/bin/claude" ]] && DISABLE_AUTOUPDATER=1 "$HOME/.local/bin/claude" --version </dev/null >/dev/null 2>&1; then
    rm -f -- "$marker"
    exit 0
  fi
  # Do not call an errexit-based installer as an if-condition in Bash.
  set +e
  (set -e; cage_install_tool claude)
  result=$?
  set -e
  if [[ $result == 0 ]]; then
    rm -f -- "$marker"
    exit 0
  fi
done
exit 1
`
