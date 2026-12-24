package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// This runs without sudo, through the guest's existing network gate. Keep
// metadata and locks private and do not run the system's APT update hooks.
// Only the explicit update action may install packages or stop Desktop.
const desktopUpdateProbe = `set -euo pipefail
export LC_ALL=C
installed=$(dpkg-query -W -f='${Version}' claude-desktop)
test "$(dpkg-query -W -f='${Status}' claude-desktop)" = 'install ok installed'
test -r /usr/share/keyrings/claude-desktop-archive-keyring.asc
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
mkdir -p "$tmp/lists/partial" "$tmp/empty" "$tmp/cache"
export APT_CONFIG="$tmp/apt.conf"
cat >"$APT_CONFIG" <<EOF
Dir::Etc::Parts "$tmp/empty";
Dir::Etc::Main "/dev/null";
Dir::Etc::sourcelist "$tmp/claude.list";
Dir::Etc::sourceparts "$tmp/empty";
Dir::State::lists "$tmp/lists";
Dir::Cache "$tmp/cache";
Acquire::Languages "none";
Acquire::Retries "0";
Acquire::https::Timeout "6";
EOF
echo 'deb [signed-by=/usr/share/keyrings/claude-desktop-archive-keyring.asc] https://downloads.claude.ai/claude-desktop/apt/stable stable main' >"$tmp/claude.list"
apt-get -o APT::Update::Error-Mode=any update >/dev/null
candidate=$(apt-cache policy claude-desktop | awk '$1 == "Candidate:" {print $2}')
dpkg --validate-version "$candidate"
if dpkg --compare-versions "$candidate" gt "$installed"; then
  printf '%s %s\n' "$installed" "$candidate"
else
  printf '%s\n' "$installed"
fi`

var desktopPackageVersion = regexp.MustCompile(`^[0-9][0-9a-zA-Z.+:~-]{0,79}$`)

func desktopUpdateResult(data []byte) ([]byte, error) {
	fields := strings.Fields(string(data))
	if len(fields) < 1 || len(fields) > 2 {
		return nil, errors.New("unexpected Desktop version response")
	}
	for _, version := range fields {
		if !desktopPackageVersion.MatchString(version) {
			return nil, errors.New("invalid Desktop package version")
		}
	}
	result := map[string]string{"installed": fields[0]}
	if len(fields) == 2 && fields[1] != fields[0] {
		result["available"] = fields[1]
	}
	return json.Marshal(result)
}

func (s *Server) claudeDesktopUpdateCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	s.mu.Lock()
	allowed := s.ready && !s.networkPaused && !s.proxyNetworkLost && !s.closing
	s.mu.Unlock()
	if !allowed || s.windowsGuest != nil || s.macosGuest != nil || !s.vmRunning() {
		jsonReply(w, map[string]bool{"checked": false})
		return
	}
	data, err := s.desktopUpdates.readFor(r.Context(), s.lifetimeContext(), time.Hour, func(ctx context.Context) ([]byte, error) {
		// Use a dedicated connection so slow mirrors cannot delay display/status.
		out, err := s.guest(ctx, desktopUpdateProbe)
		if err != nil {
			return nil, err
		}
		return desktopUpdateResult(out)
	})
	if err != nil {
		jsonReply(w, map[string]bool{"checked": false})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(data)
}
