package workbench

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Only run Bash from Git for Windows; never enter a user's WSL distribution.
func aiTestShell(t *testing.T) string {
	t.Helper()
	path, err := exec.LookPath("bash")
	if err != nil || runtime.GOOS == "windows" && !strings.Contains(strings.ToLower(path), `\git\`) {
		t.Skip("native Bash not available")
	}
	return path
}

// Exercise the read-only portion of the actual script using fixed process
// substitutes. Remove the commit branch and trap before passing it to bash.
// No apt, sudo, network, package manager, or guest environment is invoked.
func TestAIPlanWithMockedRepository(t *testing.T) {
	shell := aiTestShell(t)
	script, _, found := strings.Cut(strings.ReplaceAll(aiInstallScript, "\r\n", "\n"), "  install) test")
	if !found {
		t.Fatal("unrecognized commit boundary")
	}
	script = strings.NewReplacer(
		". /etc/os-release", "ID=debian; VERSION_ID=13",
		"work=$(mktemp -d)", "work=$PWD",
		`trap 'sudo -n /usr/bin/rm -rf -- "$work"' EXIT`, "",
		`chmod 755 "$work"`, "",
		"cat /etc/machine-id", "echo test-machine",
	).Replace(script) + "  *) exit 1;;\nesac\n"
	if strings.Contains(script, "rm -") || strings.Contains(script, "apt_run -y") {
		t.Fatal("unsafe fixture")
	}
	mock := `
provider=$1
fault=$2
origin=$3
previous=-
action=check
CAGE_APT_CONFIG=/ignored
dpkg(){ echo amd64; }
dpkg-query(){
  if [ "$fault" = held ]; then echo 'hold ok installed'; else return 1; fi
}
systemctl(){ echo inactive; }
curl(){ test "$fault" != network; }
sha256sum(){
  if [ "$#" = 0 ]; then command sha256sum; return; fi
  cat >/dev/null
  test "$fault" != key
}
sudo(){
  case " $* " in
   *" apt-cache "*)
    echo "Package: $pkg"
    if [ "$fault" = arch ]; then echo 'Architecture: arm64'; else echo 'Architecture: amd64'; fi
    echo 'Version: 1.1-2'
    echo 'Size: 1234567'
    echo 'Installed-Size: 2345678'
    printf 'SHA256: %064d\n' 0 ;;
   *" update ") test "$fault" != signature ;;
   *" -s "*)
    if [[ "$*" != *gnome-keyring* || "$*" != *socat* ]]; then exit 2; fi
    echo "Inst $pkg (1.1-2 mock [amd64])"
    if [ "$fault" = removal ]; then echo 'Remv systemd'; fi
    if [ "$fault" = unrelated ]; then echo 'Inst other [1.0] (2.0 mock [amd64])'; fi ;;
   *) exit 2;;
  esac
}
`
	for _, row := range []struct{ provider, fault string }{
		{"codex", "ok"}, {"antigravity", "ok"}, {"codex", "held"}, {"codex", "key"}, {"codex", "arch"}, {"antigravity", "network"}, {"antigravity", "signature"}, {"codex", "removal"}, {"antigravity", "unrelated"},
	} {
		t.Run(row.provider+"-"+row.fault, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, shell, "--noprofile", "--norc", "-s", "--", row.provider, row.fault, aiOrigin(row.provider))
			cmd.Dir = t.TempDir()
			cmd.Stdin = strings.NewReader(mock + script)
			data, err := cmd.CombinedOutput()
			if ctx.Err() != nil {
				t.Fatal(ctx.Err())
			}
			if row.fault == "ok" {
				if _, e := parseAIPlan(string(data)); err != nil || e != nil {
					t.Fatal(err, e, string(data))
				}
			} else if err == nil || len(data) != 0 {
				t.Fatal("unsafe plan accepted", string(data))
			}
		})
	}
}

func TestAIViewerBoundLogin(t *testing.T) {
	s := testServer(t)
	first, second := s.trackAIViewer(aiS), s.trackAIViewer(aiS)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s.aiClients.login = &aiLogin{session: aiSession{aiS, aiA}, cancel: cancel}
	first()
	if ctx.Err() != nil {
		t.Fatal("still connected")
	}
	second()
	if ctx.Err() == nil || len(s.aiClients.viewers) != 0 {
		t.Fatal("last viewer did not revoke login")
	}
}
func TestAIClientOffSwitch(t *testing.T) {
	s := testServer(t)
	t.Setenv("CCBOX_DISABLE_AI_CLIENTS", "1")
	if w := aiRequest(s, "GET", "/api/ai-clients", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"supported":false`) {
		t.Fatal(w.Code, w.Body)
	}
	if w := aiRequest(s, "GET", "/api/ai-profiles", ""); w.Code != 404 {
		t.Fatal(w.Code, w.Body)
	}
}
