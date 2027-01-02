package cage

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAbsoluteGuestOpenerStaysInNumberedDesktop(t *testing.T) {
	shell, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh unavailable")
	}
	root := filepath.ToSlash(t.TempDir())
	runtime := root + "/run/ccbox-claude-desktop-2"
	if err := os.MkdirAll(runtime, 0700); err != nil {
		t.Fatal(err)
	}
	script := strings.NewReplacer(
		"/run/ccbox-claude-desktop-", "$test_root/run/ccbox-claude-desktop-",
		"/usr/local/bin/ccbox-instance-open", "printf '%s'",
	).Replace(guestOpen)
	script = `test_root=$(cd "$2" && pwd -P) || exit
export HOME="$test_root/.local/share/ccbox-desktop-instances/2/home"
export CCBOX_DESKTOP_DATA="${HOME%/home}/app" XDG_RUNTIME_DIR="$test_root/run/ccbox-claude-desktop-2$3"
unset CAGE_CLAUDE_LOGIN
sudo() { return 11; }
set -- "$1"
` + script
	for _, tc := range []struct {
		url, runtimeSuffix string
		ok                 bool
	}{
		{"https://example.invalid/login", "", true},
		{"claude://callback", "", true},
		{"claude://callback", "-unrelated", false},
	} {
		cmd := exec.Command(shell, "-c", script, "open", tc.url, root, tc.runtimeSuffix)
		out, err := cmd.CombinedOutput()
		if tc.ok && (err != nil || string(out) != tc.url) || !tc.ok && err == nil {
			t.Fatalf("opener routing: %q, %v; wanted success=%v", out, err, tc.ok)
		}
	}
}

func TestDesktopCallbackFocusAfterHandoff(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	for _, identity := range []string{"cage", "cage-browser"} {
		for _, tc := range []struct {
			name, url, path, login string
			fail, parameter        bool
		}{
			{"callback", "claude://login?code=private-test-value", "/desktop-focus", "", false, false},
			{"failed-callback", "claude://login?code=private-test-value", "", "", true, false},
			{"web-link", "https://example.com/login", "/new", "", false, false},
			{"cli-login", "https://claude.ai/oauth/authorize?state=private-test-value", "/login-open", "1234567890abcdef", false, false},
			{"finish-cli-login", "--finish-login", "/login-finish", "1234567890abcdef", false, false},
			{"cli-login-argument", "https://claude.ai/oauth/authorize?state=private-test-value", "/login-open", strings.Repeat("a", 24), false, true},
			{"saved-cli-login-argument", "https://claude.ai/oauth/authorize?state=private-test-value", "/login-open", strings.Repeat("c", 32), false, true},
			{"finish-saved-cli-login-argument", "--finish-login", "/login-finish", strings.Repeat("c", 32), false, true},
			{"finish-cli-login-argument", "--finish-login", "/login-finish", strings.Repeat("a", 24), false, true},
		} {
			t.Run(identity+"/"+tc.name, func(t *testing.T) {
				dir := t.TempDir()
				type request struct{ Path, Auth, URL, Login string }
				requests := make(chan request, 2)
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var body struct {
						URL   string `json:"url"`
						Login string `json:"login"`
					}
					_ = json.NewDecoder(r.Body).Decode(&body)
					requests <- request{r.URL.Path, r.Header.Get("Authorization"), body.URL, body.Login}
					w.Write([]byte(`{"ok":true}`))
				}))
				defer server.Close()
				config := filepath.Join(dir, "control.json")
				if err := os.WriteFile(config, []byte(`{"token":"test-only"}`), 0600); err != nil {
					t.Fatal(err)
				}
				// Preserve the production shell flow; sudo only substitutes the two
				// guest identities and the app. Node performs the real HTTP request.
				fixture := `id() { printf '%s\n' "$TEST_IDENTITY"; }
sudo() {
	shift
	user=$1
	shift
	if [ "$user" = cage ]; then return "$CALLBACK_EXIT"; fi
	if [ "$TEST_IDENTITY" = cage-browser ]; then echo 'sudo denied' >&2; return 1; fi
	shift
	"$TEST_NODE" "$@"
}
`
				configJSON, _ := json.Marshal(filepath.ToSlash(config))
				script := strings.ReplaceAll(guestOpen, `"/etc/claude-cage/browser-control.json"`, string(configJSON))
				script = strings.ReplaceAll(script, "http://127.0.0.1:18500", server.URL)
				script = strings.ReplaceAll(script, "/usr/bin/node", "\"$TEST_NODE\"")
				code := "0"
				if tc.fail {
					code = "1"
				}
				args := []string{"-c", fixture + script, "open"}
				login := tc.login
				if tc.parameter {
					args = append(args, "--login-id", tc.login)
					login = ""
				}
				args = append(args, tc.url)
				cmd := exec.Command("sh", args...)
				cmd.Env = append(os.Environ(), "MSYS2_ARG_CONV_EXCL=*", "TEST_NODE="+filepath.ToSlash(node), "TEST_IDENTITY="+identity, "CALLBACK_EXIT="+code, "CAGE_CLAUDE_LOGIN="+login)
				out, err := cmd.CombinedOutput()
				if tc.fail {
					if err == nil {
						t.Fatal("failed handoff reported success")
					}
					select {
					case r := <-requests:
						t.Fatalf("failed handoff emitted focus: %+v", r)
					default:
					}
					return
				}
				if err != nil {
					t.Fatalf("%v: %s", err, out)
				}
				select {
				case r := <-requests:
					wantURL := ""
					if tc.path == "/new" || tc.path == "/login-open" {
						wantURL = tc.url
					}
					if r.Path != tc.path || r.Auth != "Bearer test-only" || r.URL != wantURL || r.Login != tc.login {
						t.Fatalf("unexpected request: %+v", r)
					}
				default:
					t.Fatal("handoff notification missing")
				}
			})
		}
	}
}

func TestTailnetBrowserOpenPassesOnlyReturnSignal(t *testing.T) {
	bin := t.TempDir()
	helper := filepath.Join(bin, "return-helper")
	if err := os.WriteFile(helper, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\""), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "sudo"), []byte("#!/bin/sh\nshift 4\nexec \"$@\""), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "id"), []byte("#!/bin/sh\nprintf '%s' \"$TEST_IDENTITY\""), 0755); err != nil {
		t.Fatal(err)
	}
	script := strings.ReplaceAll(guestOpen, "/usr/local/bin/cage-tailnet", filepath.ToSlash(helper))
	for _, identity := range []string{"cage", "cage-browser"} {
		cmd := exec.Command("sh", "-c", script, "open", "tailscale://return?code=private-fixture")
		cmd.Env = append(os.Environ(), "PATH="+bin+":/usr/bin:/bin", "TEST_IDENTITY="+identity)
		if out, err := cmd.CombinedOutput(); err != nil || string(out) != "--browser-return\n" {
			t.Fatalf("unexpected handoff for %s: %q %v", identity, out, err)
		}
	}
}

func TestClaudeDesktopInstallerRejectsUntrustedKey(t *testing.T) {
	dir := t.TempDir()
	commands := map[string]string{
		"sudo":      "#!/bin/sh\nif [ \"$1\" = env ]; then exec \"$@\"; fi\necho blocked-privileged-operation >&2; exit 97\n",
		"apt-get":   "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$HOME/apt-requests\"\n",
		"systemctl": "#!/bin/sh\nexit 3\n",
		"flock":     "#!/bin/sh\nexit 0\n",
		"dpkg":      "#!/bin/sh\necho arm64\n",
		"curl":      "#!/bin/sh\nexit 0\n",
		"gpg":       "#!/bin/sh\necho 'fpr:::::::::UNTRUSTEDKEY:'\n",
	}
	for name, body := range commands {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0755); err != nil {
			t.Fatal(err)
		}
	}
	prelude := ToolInstallPrelude()
	install, ok := strings.CutPrefix(ClaudeDesktopInstallScript(), prelude)
	if !ok {
		t.Fatal("desktop installer missing download prelude")
	}
	cmd := guestToolShell(t, dir, prelude, install)
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "signing key did not match") {
		t.Fatalf("untrusted key was not rejected: %v %s", err, out)
	}
	requests, readErr := os.ReadFile(filepath.Join(dir, "apt-requests"))
	if readErr != nil || len(requests) == 0 {
		t.Fatalf("missing dependency requests: %v", readErr)
	}
	if strings.Contains(string(requests), "claude-desktop") {
		t.Fatal("desktop package requested before source authentication")
	}
}

func TestDesktopLaunchBeforeFirstWindow(t *testing.T) {
	_, launch, ok := strings.Cut(claudeDesktopSession, "export GTK_USE_PORTAL=1\n")
	if !ok {
		t.Fatal("missing app launch")
	}
	for _, tc := range []struct {
		mode, calls string
		code        int
	}{
		{"normal", "inline ready", 0},
		{"retry", "inline direct ready", 0},
		{"fail", "inline direct", 73},
		{"terminated", "inline", 73},
		{"closed", "inline ready", 1},
		{"no-node", "direct ready", 0},
		{"timeout", "inline", 74},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			dir := t.TempDir()
			script := strings.NewReplacer(
				"/usr/local/bin/cage-input-session", "mock_launch",
				"[ -x /usr/bin/node ]", `[ "$mode" != no-node ]`,
				"[ -r /usr/local/lib/desktop-inline.mjs ]", "true",
				"seq 1 200", "seq 1 15",
			).Replace(launch)
			cmd := exec.Command("bash", "-c", `set -euo pipefail
mode=$1
if [[ $mode == timeout ]]; then
  trap 'if [[ -n ${app_pid:-} ]]; then kill "$app_pid" 2>/dev/null || true; wait "$app_pid" || true; fi' EXIT
fi
export XDG_RUNTIME_DIR=$PWD CAGE_NOTIFY_SOCKET=fake
profile_args=("--user-data-dir=/fake/profile with spaces")
scale_args=(--force-device-scale-factor=2)
mock_launch() {
  case "$1" in
    /usr/bin/node) kind=inline ;;
    /usr/bin/python3) kind=direct ;;
    *) exit 99 ;;
  esac
  echo "$kind" >> calls
  printf '%s\n' "$@" > "$kind.args"
  if [[ $mode == terminated ]]; then exit 143; fi
  if [[ $mode == fail || ($mode == retry && $kind == inline) ]]; then
    echo 'ProcessSingleton: sensitive-example' >&2
    exit 1
  fi
  # Keep the process alive past the fixture's deadline on fast POSIX shells.
  if [[ $mode == timeout ]]; then exec sleep 30; fi
  touch visible
  for i in $(seq 1 50); do
    if test -f notified; then [[ $mode != closed ]]; exit; fi
    sleep .02
  done
  exit 2
}
xprop() { if test -f visible; then echo 'window id # 0x1'; fi; }
systemd-notify() { echo ready >> calls; touch notified; }
`+script, "fixture", tc.mode)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.code || strings.Contains(string(out), "sensitive-example") {
				t.Fatalf("exit %v, want %d: %s", err, tc.code, out)
			}
			if tc.mode == "fail" && !strings.Contains(string(out), "desktop launch: profile busy") {
				t.Fatal("lost safe diagnostic category", string(out))
			}
			calls, err := os.ReadFile(filepath.Join(dir, "calls"))
			if err != nil || strings.Join(strings.Fields(string(calls)), " ") != tc.calls {
				t.Fatalf("calls %s, want %s", calls, tc.calls)
			}
			if strings.Contains(tc.calls, "direct") {
				args, err := os.ReadFile(filepath.Join(dir, "direct.args"))
				if err != nil || !strings.Contains(string(args), "client_runtime.py\nclaude-desktop\n--user-data-dir=/fake/profile with spaces\n--force-device-scale-factor=2\n--password-store=gnome-libsecret") || strings.Contains(string(args), "remote-debugging") {
					t.Fatalf("lost launch settings: %s", args)
				}
			}
		})
	}
}

func TestDesktopStartReportsSessionFailure(t *testing.T) {
	_, poll, ok := strings.Cut(claudeDesktopStart, "for i in $(seq 1 300); do")
	if !ok {
		t.Fatal("missing post-unlock poll")
	}
	for _, tc := range []struct{ code, reason string }{
		{"71", "密钥环解锁失败"},
		{"72", "文件服务未就绪"},
		{"73", "窗口出现前退出"},
		{"74", "等待窗口超时"},
		{"1", "图形会话启动失败"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			script := `set -euo pipefail
unit=ccbox-claude-desktop@2.service
status=$1
systemctl() {
  case "$1" in
    is-active) return 3 ;;
    is-failed) return 0 ;;
    show) test "$*" = "show -p ExecMainStatus --value $unit" && echo "$status" ;;
  esac
}
for i in 1; do
` + poll
			cmd := exec.Command("bash", "-c", script, "fixture", tc.code)
			cmd.Dir = t.TempDir()
			out, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(out), tc.reason) || tc.code != "71" && strings.Contains(string(out), "密钥环") {
				t.Fatalf("unexpected failure: %s (%v)", out, err)
			}
		})
	}
}

func TestClaudeDesktopScriptsParse(t *testing.T) {
	for name, script := range map[string]string{"install": ClaudeDesktopInstallScript(), "provision": ClaudeDesktopProvisionScript(), "session": claudeDesktopSession, "start": claudeDesktopStart, "open": claudeDesktopOpen, "browser-open": guestOpen} {
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command("bash", "-n")
			cmd.Stdin = strings.NewReader(script)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
		})
	}
}
