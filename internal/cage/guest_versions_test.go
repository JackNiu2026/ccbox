package cage

import (
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestGuestManifestIsPublishedOnlyAfterSuccessfulServiceStart(t *testing.T) {
	for _, body := range []string{"printf started; exit 0", "printf broken; exit 7"} {
		t.Run(body, func(t *testing.T) {
			dir := t.TempDir()
			marker := filepath.Join(dir, "published")
			// Observe privileged actions without touching the host's /etc or running services.
			sudo := `#!/bin/sh
case "$1" in
 python3)
  script=$(cat)
  case "$script" in
   *tempfile.mkstemp*) printf published > "$AUDIT_MARKER"; rm -f "$AUDIT_MARKER.updating";;
   *) touch "$AUDIT_MARKER.updating";;
  esac;;
 *) exit 91;;
esac
`
			if err := os.WriteFile(filepath.Join(dir, "sudo"), []byte(sudo), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(marker, []byte("old"), 0600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("bash", "-c", markGuestStart(body))
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "AUDIT_MARKER="+marker)
			_, err := cmd.CombinedOutput()
			data, readErr := os.ReadFile(marker)
			if strings.Contains(body, "exit 0") {
				if err != nil || readErr != nil || string(data) != "published" {
					t.Fatal("successful startup did not publish manifest", err, readErr)
				}
			} else if err == nil || readErr != nil || string(data) != "old" {
				t.Fatal("failed startup lost the last complete manifest", err, readErr)
			} else if _, markerErr := os.Stat(marker + ".updating"); markerErr != nil {
				t.Fatal("failed startup did not retain the recovery marker", markerErr)
			}
		})
	}
}

func TestToolDownloadWithRealCurlAndTLS(t *testing.T) {
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl unavailable")
	}
	dir := t.TempDir()
	if _, err := exec.LookPath("sha256sum"); err != nil || runtime.GOOS == "darwin" {
		if _, err := exec.LookPath("shasum"); err != nil {
			t.Skip("SHA-256 tool unavailable")
		}
		if err := os.WriteFile(filepath.Join(dir, "sha256sum"), []byte("#!/bin/sh\nexec shasum -a 256 \"$@\"\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	data := "complete download bytes"
	var calls atomic.Int32
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", fmt.Sprint(len(data)))
			return
		}
		if calls.Add(1) == 1 {
			w.Header().Set("Content-Length", fmt.Sprint(len(data)))
			fmt.Fprint(w, data[:5])
			return
		}
		if r.Header.Get("Range") != "bytes=5-" {
			t.Errorf("range: %q", r.Header.Get("Range"))
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes 5-%d/%d", len(data)-1, len(data)))
		w.WriteHeader(206)
		fmt.Fprint(w, data[5:])
	}))
	defer s.Close()
	ca := filepath.Join(dir, "ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256([]byte(data))
	// The guest prelude exceeds Windows' command-line limit. Use a real
	// script file so curl and the verification tools keep their normal stdin.
	script := "set -euo pipefail\n" + ToolInstallPrelude() + `cage_download_tool "$DOWNLOAD_URL" "$DOWNLOAD_HASH" "$HOME/package"
cage_download_tool "$DOWNLOAD_URL" "$DOWNLOAD_HASH" "$HOME/package"`
	filename := filepath.Join(dir, "download.sh")
	if err := os.WriteFile(filename, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", filepath.ToSlash(filename))
	cmd.Env = append(os.Environ(), "HOME="+filepath.ToSlash(dir), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"), "CURL_CA_BUNDLE="+filepath.ToSlash(ca), "DOWNLOAD_URL="+s.URL, fmt.Sprintf("DOWNLOAD_HASH=%x", hash), "NO_PROXY=127.0.0.1", "no_proxy=127.0.0.1")
	if runtime.GOOS == "windows" {
		// Windows curl uses Schannel and ignores CURL_CA_BUNDLE. Pin the
		// fixture's CA in this subprocess only, including Python's curl calls.
		config := "cacert = \"" + filepath.ToSlash(ca) + "\"\n"
		if err := os.WriteFile(filepath.Join(dir, ".curlrc"), []byte(config), 0600); err != nil {
			t.Fatal(err)
		}
		cmd.Env = append(cmd.Env, "CURL_HOME="+filepath.ToSlash(dir))
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	got, err := os.ReadFile(filepath.Join(dir, "package"))
	if err != nil || string(got) != data || calls.Load() != 2 {
		t.Fatalf("%q %v calls=%d", got, err, calls.Load())
	}
}

func TestToolDownloadIdleTimeoutAndManualResume(t *testing.T) {
	for _, tool := range []string{"curl", "python3", "bash", "shasum"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " unavailable")
		}
	}
	for _, mode := range []string{"slow", "stalled", "no-body"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			for name, body := range map[string]string{
				"sha256sum": "#!/bin/sh\nexec shasum -a 256 \"$@\"\n",
				"sleep":     "#!/bin/sh\nexit 0\n",
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0755); err != nil {
					t.Fatal(err)
				}
			}
			const data = "abcdefghijklmnop"
			var calls atomic.Int32
			var recovered atomic.Bool
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodHead {
					w.Header().Set("Content-Length", fmt.Sprint(len(data)))
					return
				}
				call := calls.Add(1)
				offset := 0
				if mode == "stalled" {
					offset = int(call - 1)
				}
				wantRange := ""
				if offset > 0 {
					wantRange = fmt.Sprintf("bytes=%d-", offset)
				}
				if r.Header.Get("Range") != wantRange {
					t.Errorf("range = %q, want %q", r.Header.Get("Range"), wantRange)
				}
				w.Header().Set("Content-Length", fmt.Sprint(len(data)-offset))
				if offset > 0 {
					w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", offset, len(data)-1, len(data)))
					w.WriteHeader(http.StatusPartialContent)
				}
				if recovered.Load() {
					fmt.Fprint(w, data[offset:])
					return
				}
				if mode == "slow" {
					for i := range len(data) {
						fmt.Fprint(w, data[i:i+1])
						w.(http.Flusher).Flush()
						select {
						case <-r.Context().Done():
							return
						case <-time.After(100 * time.Millisecond):
						}
					}
					return
				}
				if mode == "stalled" {
					fmt.Fprint(w, data[offset:offset+1])
				}
				w.(http.Flusher).Flush()
				<-r.Context().Done()
			}))
			defer s.Close()
			ca := filepath.Join(dir, "ca.pem")
			if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw}), 0600); err != nil {
				t.Fatal(err)
			}
			hash := sha256.Sum256([]byte(data))
			run := func() ([]byte, error) {
				// Shorten only the test's idle interval; use the real curl, TLS,
				// filesystem, checksum, automatic retries and manual continuation.
				prelude := strings.Replace(ToolInstallPrelude(), "idle_timeout = 60", "idle_timeout = 0.5", 1)
				cmd := exec.CommandContext(t.Context(), "bash", "-c", prelude+`cage_download_tool "$DOWNLOAD_URL" "$DOWNLOAD_HASH" "$HOME/package"`)
				cmd.Env = append(os.Environ(), "CAGE_SETUP_PROGRESS=1", "HOME="+dir, "PATH="+dir+":"+os.Getenv("PATH"), "CURL_CA_BUNDLE="+ca, "DOWNLOAD_URL="+s.URL, fmt.Sprintf("DOWNLOAD_HASH=%x", hash), "NO_PROXY=127.0.0.1", "no_proxy=127.0.0.1")
				return cmd.CombinedOutput()
			}
			out, err := run()
			if mode == "slow" {
				if !strings.Contains(string(out), "CAGE_TOOL_BYTES package 0") || !strings.Contains(string(out), "CAGE_TOOL_BYTES package 16") {
					t.Fatalf("real tool transfer did not publish its byte counts: %s", out)
				}
				if err != nil || calls.Load() != 1 {
					t.Fatalf("progressing download interrupted: %v calls=%d %s", err, calls.Load(), out)
				}
			} else {
				if err == nil || calls.Load() != 4 || !strings.Contains(string(out), "no data") {
					t.Fatalf("stalled download did not exhaust idle retries: %v calls=%d %s", err, calls.Load(), out)
				}
				if _, err := os.Stat(filepath.Join(dir, "package")); !os.IsNotExist(err) {
					t.Fatal("incomplete file published")
				}
				if mode == "stalled" {
					got, err := os.ReadFile(filepath.Join(dir, "package.part"))
					if err != nil || string(got) != data[:4] {
						t.Fatalf("partial data lost: %q %v", got, err)
					}
				}
				recovered.Store(true)
				if out, err := run(); err != nil || calls.Load() != 5 {
					t.Fatalf("manual continuation failed: %v calls=%d %s", err, calls.Load(), out)
				}
			}
			got, err := os.ReadFile(filepath.Join(dir, "package"))
			if err != nil || string(got) != data {
				t.Fatalf("download not verified and published: %q %v", got, err)
			}
		})
	}
}

func TestClaudeNativeCacheUsesGuestArchitectureAndIntegrity(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq unavailable")
	}
	for _, arch := range []string{"arm64", "amd64"} {
		t.Run(arch, func(t *testing.T) {
			dir := t.TempDir()
			hash := sha512.Sum512([]byte("native-package"))
			packageName := "claude-code-linux-arm64"
			if arch == "amd64" {
				packageName = "claude-code-linux-x64"
			}
			commands := map[string]string{
				"dpkg":       "#!/bin/sh\nif [ \"$1\" = --print-architecture ]; then echo \"$TEST_ARCH\"; else exit 1; fi\n",
				"claude":     "#!/bin/sh\necho 1.0.0\n",
				"npm-claude": "#!/bin/sh\necho '9.8.7 (Claude Code)'\n",
				"flock":      "#!/bin/sh\nexit 0\n",
				"curl": `#!/bin/sh
for arg in "$@"; do [ "$arg" != --head ] || exit 0; done
while [ "$#" -gt 0 ]; do
  case "$1" in
    https://cdn.npmmirror.com/packages/%40anthropic-ai/"$TEST_PACKAGE"/9.8.7/"$TEST_PACKAGE"-9.8.7.tgz)
      body=native-package
      [ "$TEST_ARCH" != amd64 ] || body=corrupt-mirror
      echo mirror >> "$HOME/sources";;
    https://registry.npmjs.org/"$TEST_PACKAGE".tgz)
      body=native-package
      echo upstream >> "$HOME/sources";;
    -o) shift; printf %s "${body:?unexpected source}" > "$1"; printf 200; exit;;
  esac
  shift
done
exit 1
`,
				"npm": `#!/bin/sh
case "$1" in
view)
  if [ "$3" = @anthropic-ai/claude-code@latest ]; then
    test "$4 $5" = 'version --json' || exit 96
    printf '"9.8.7"'; exit
  fi
  test "$3" = "@anthropic-ai/$TEST_PACKAGE@9.8.7" || exit 91
  printf '{"integrity":"sha512-%s","tarball":"https://registry.npmjs.org/%s.tgz"}' "$TEST_INTEGRITY" "$TEST_PACKAGE";;
cache)
  test "$2 $3 $4" = 'add --offline --ignore-scripts' || exit 92
  test "$(cat "$5")" = native-package || exit 93
  printf cached > "$HOME/cached";;
install)
  test -f "$HOME/cached" || exit 94
  test "$3" = --prefix && test "$4" = "$HOME/.local" && test "$5" = --global || exit 97
  test "$6" = '@anthropic-ai/claude-code@9.8.7' || exit 97
  pkg="$4/lib/node_modules/@anthropic-ai/claude-code"
  mkdir -p "$4/bin" "$pkg" && cp "$HOME/npm-claude" "$pkg/cli.js" || exit 98
  ln -sfn "$pkg/cli.js" "$4/bin/claude" || exit 98
  printf installed > "$HOME/installed";;
prefix)
  test "$2" = --global || exit 99
  printf '/usr\n';;
config)
  test -f "$HOME/installed" || exit 90
  test "$2 $3" = 'set --location=user' && test "$4" = "prefix=$HOME/.local" || exit 99
  printf '%s\n' "$4" > "$HOME/npm-prefix";;
*) exit 95;;
esac
`,
			}
			if _, err := exec.LookPath("sha512sum"); err != nil || runtime.GOOS == "darwin" {
				if _, err := exec.LookPath("shasum"); err != nil {
					t.Skip("SHA-512 tool unavailable")
				}
				commands["sha512sum"] = "#!/bin/sh\nexec shasum -a 512 \"$@\"\n"
			}
			for name, body := range commands {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0755); err != nil {
					t.Fatal(err)
				}
			}
			// The simulated amd64 guest may be running on an arm64 test host.
			cpuinfo := filepath.Join(dir, "cpuinfo")
			if err := os.WriteFile(cpuinfo, []byte("flags\t: ssse3 sse4_1 sse4_2 popcnt\n"), 0600); err != nil {
				t.Fatal(err)
			}
			prelude := strings.ReplaceAll(ToolInstallPrelude(), "/proc/cpuinfo", `"$HOME/cpuinfo"`)
			cmd := exec.Command("bash", "-c", prelude+"cage_install_tool claude")
			cmd.Env = append(os.Environ(), "HOME="+dir, "PATH="+dir+":"+os.Getenv("PATH"), "TEST_ARCH="+arch, "TEST_PACKAGE="+packageName, "TEST_INTEGRITY="+base64.StdEncoding.EncodeToString(hash[:]))
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, out)
			}
			if _, err := os.Stat(filepath.Join(dir, "installed")); err != nil {
				t.Fatal(err)
			}
			if got, err := os.ReadFile(filepath.Join(dir, "npm-prefix")); err != nil || string(got) != "prefix="+filepath.Join(dir, ".local")+"\n" {
				t.Fatalf("fresh install did not configure npm prefix: %q %v", got, err)
			}
			want := "upstream\n"
			if got, err := os.ReadFile(filepath.Join(dir, "sources")); err != nil || string(got) != want {
				t.Fatalf("sources: %q, want %q (%v)", got, want, err)
			}
			t.Run("npm成功但CLI不可用", func(t *testing.T) {
				const diagnostic = "claude native binary not installed"
				stub := "#!/bin/sh\necho '" + diagnostic + "' >&2\nexit 1\n"
				if err := os.WriteFile(filepath.Join(dir, "npm-claude"), []byte(stub), 0755); err != nil {
					t.Fatal(err)
				}
				reinstall := exec.Command("bash", "-c", prelude+"cage_install_tool claude")
				reinstall.Env = cmd.Env
				if out, err := reinstall.CombinedOutput(); err == nil || !strings.Contains(string(out), diagnostic) {
					t.Fatalf("安装应返回失败并保留 CLI 报错，实际结果：%v\n%s", err, out)
				}
			})
			if arch == "amd64" {
				if err := os.WriteFile(cpuinfo, []byte("flags\t: sse2 sse4a popcnt\n"), 0600); err != nil {
					t.Fatal(err)
				}
				retry := exec.Command("bash", "-c", prelude+"cage_install_tool claude")
				retry.Env = cmd.Env
				if out, err := retry.CombinedOutput(); err == nil || !strings.Contains(string(out), "需要 SSE4.2") {
					t.Fatalf("missing guest CPU feature should stop Claude setup: %v %s", err, out)
				}
			}
		})
	}
}

func TestClaudeLatestResolutionPreservesNewerInstallAndRejectsBadMetadata(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq unavailable")
	}
	for _, metadata := range []string{`"9.8.7"`, `"latest"`, `{}`, `"9.8.7;touch bad"`, `null`} {
		t.Run(metadata, func(t *testing.T) {
			dir := t.TempDir()
			// Exercise the real installation entry point. Resolving latest is
			// mandatory even when an existing install satisfies the old floor.
			cmd := exec.Command("bash", "-c", ToolInstallPrelude()+`
dpkg() {
  if [ "$1" = --print-architecture ]; then echo arm64; return; fi
  test "$*" = '--compare-versions 9.9.9 ge 9.8.7'
}
claude() { echo '9.9.9 (Claude Code)'; }
npm() {
  printf '%s\n' "$*" >> "$HOME/npm-calls"
  test "$*" = 'view --registry=https://registry.npmjs.org @anthropic-ai/claude-code@latest version --json' || return 98
  printf '%s' "$TEST_METADATA"
}
cage_install_tool claude`)
			cmd.Env = append(os.Environ(), "HOME="+dir, "TEST_METADATA="+metadata)
			out, err := cmd.CombinedOutput()
			calls, readErr := os.ReadFile(filepath.Join(dir, "npm-calls"))
			if readErr != nil || string(calls) != "view --registry=https://registry.npmjs.org @anthropic-ai/claude-code@latest version --json\n" {
				t.Fatalf("resolution reached cache/install or repeated the lookup: %q %v", calls, readErr)
			}
			if metadata == `"9.8.7"` {
				if err != nil || !strings.Contains(string(out), "already meets required version 9.8.7") {
					t.Fatalf("newer install changed or latest not resolved: %v %s", err, out)
				}
			} else if err == nil {
				t.Fatalf("bad metadata accepted: %s", out)
			}
		})
	}
}

func TestClaudeToolsUpdateRepairsExistingNPMPrefixWithoutReinstalling(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq unavailable")
	}
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("npm unavailable")
	}
	for _, install := range []string{"npm", "native"} {
		t.Run(install, func(t *testing.T) {
			dir := t.TempDir()
			cmd := exec.Command("bash", "-c", ToolInstallPrelude()+`
set -euo pipefail
unset npm_config_prefix NPM_CONFIG_PREFIX npm_config_userconfig NPM_CONFIG_USERCONFIG
export PREFIX=/usr npm_config_userconfig="$HOME/.npmrc" npm_config_globalconfig="$HOME/global-npmrc"
export PATH="$HOME/.local/bin:$PATH"
package="$HOME/.local/lib/node_modules/@anthropic-ai/claude-code/bin"
mkdir -p "$HOME/.local/bin" "$package"
printf 'fund=false\n' > "$HOME/.npmrc"
printf 'fetch-retries=1\n' > "$HOME/global-npmrc"
printf '#!/bin/sh\nprintf "9.9.9 (Claude Code)\\n"\n' > "$package/claude.exe"
chmod +x "$package/claude.exe"
if [ "$TEST_INSTALL" = npm ]; then
  ln -s ../lib/node_modules/@anthropic-ai/claude-code/bin/claude.exe "$HOME/.local/bin/claude"
else
  # An old npm package may still be on disk after a native install.
  cp "$package/claude.exe" "$HOME/.local/bin/claude"
fi
dpkg() {
  if [ "$1" = --print-architecture ]; then echo arm64; return; fi
  test "$*" = '--compare-versions 9.9.9 ge 9.8.7'
}
npm() {
  if [ "$1" = view ]; then printf '"9.8.7"'; return; fi
  if [ "$1" = config ]; then printf 'config\n' >> "$HOME/config-writes"; fi
  case "$1" in prefix|config) command npm "$@";; *) return 1;; esac
}
test "$(npm prefix --global)" = /usr
cage_install_tool claude
cage_install_tool claude
grep -qx 'fund=false' "$HOME/.npmrc"
test "$(cat "$HOME/global-npmrc")" = 'fetch-retries=1'
if [ "$TEST_INSTALL" = npm ]; then
  grep -qx "prefix=$HOME/.local" "$HOME/.npmrc"
  test "$(npm prefix --global)" = "$HOME/.local"
  test "$(cat "$HOME/config-writes")" = config
else
  test "$(cat "$HOME/.npmrc")" = 'fund=false'
  test "$(npm prefix --global)" = /usr
  test ! -e "$HOME/config-writes"
fi
`)
			cmd.Env = append(os.Environ(), "HOME="+dir, "TEST_INSTALL="+install)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("existing %s installation: %v\n%s", install, err, out)
			}
		})
	}
}

func TestGeneratedGuestScriptsParseAsBash(t *testing.T) {
	for name, script := range map[string]string{"start": DefaultConfig().StartScript(), "tools": ToolsUpdateScript(), "first-install-functions": ToolInstallPrelude()} {
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command("bash", "-n")
			cmd.Stdin = strings.NewReader(script)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
		})
	}
}

func TestChromiumPrefetchFallsBackButPropagatesCancellation(t *testing.T) {
	for _, status := range []int{1, 143} {
		cmd := guestToolShell(t, t.TempDir(), ToolInstallPrelude(), fmt.Sprintf("set -e\nsudo() { cat >/dev/null; return %d; }\n", status)+"cage_cache_chromium --only-upgrade chromium\necho normal-apt")
		out, err := cmd.CombinedOutput()
		fellBack := err == nil && strings.Contains(string(out), "normal-apt")
		if (status == 1 && !fellBack) || (status == 143 && (err == nil || cmd.ProcessState.ExitCode() != 143)) {
			t.Fatalf("prefetch exit %d: %v %s", status, err, out)
		}
	}
}

func TestPinnedToolInstallerRejectsWrongHashBeforeInstalling(t *testing.T) {
	dir := t.TempDir()
	commands := map[string]string{
		"flock":       "#!/bin/sh\nexit 0\n",
		"dpkg":        "#!/bin/sh\nif [ \"$1\" = --print-architecture ]; then echo arm64; else exit 1; fi\n",
		"code-server": "#!/bin/sh\necho 1.0.0\n",
		"curl":        "#!/bin/sh\nwhile [ \"$#\" -gt 0 ]; do if [ \"$1\" = -o ]; then shift; printf altered-package > \"$1\"; exit; fi; shift; done\nexit 1\n",
		"sha256sum":   "#!/bin/sh\ncat >/dev/null\nexit 1\n",
		"sudo":        "#!/bin/sh\nprintf attempted > \"$AUDIT_INSTALL\"\nexit 0\n",
	}
	for name, content := range commands {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0755); err != nil {
			t.Fatal(err)
		}
	}
	installed := filepath.Join(dir, "installed")
	cmd := guestToolShell(t, dir, ToolInstallPrelude(), "cage_install_tool code-server")
	cmd.Env = append(cmd.Env, "AUDIT_INSTALL="+installed)
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "checksum mismatch") {
		t.Fatalf("changed download accepted: %v %s", err, out)
	}
	if _, err := os.Stat(installed); !os.IsNotExist(err) {
		t.Fatal("installer ran before verifying the artifact")
	}
}

func TestPinnedToolVersionIgnoresFirstRunNotices(t *testing.T) {
	for _, version := range []string{"4.144.0", "v4.144.1", "4.144.0-rc.1"} {
		t.Run(version, func(t *testing.T) {
			dir := t.TempDir()
			commands := map[string]string{
				"code-server": "#!/bin/sh\nprintf '%s\\n' '[2026-11-05T14:58:49.600Z] info Wrote default config file' '" + version + " commit with Code 1.144.0'\n",
				"dpkg":        "#!/bin/sh\nif [ \"$1\" = --print-architecture ]; then echo arm64; else test \"$2\" = \"${EXPECTED_VERSION#v}\"; fi\n",
				"curl":        "#!/bin/sh\necho unexpected-download >&2\nexit 90\n",
			}
			for name, body := range commands {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0755); err != nil {
					t.Fatal(err)
				}
			}
			cmd := guestToolShell(t, dir, ToolInstallPrelude(), "cage_install_tool code-server")
			cmd.Env = append(cmd.Env, "EXPECTED_VERSION="+version)
			out, err := cmd.CombinedOutput()
			if err != nil || !strings.Contains(string(out), "already meets") {
				t.Fatalf("%v: %s", err, out)
			}
		})
	}
}

func TestToolDownloadKeepsPartialAndResumes(t *testing.T) {
	dir := t.TempDir()
	commands := map[string]string{
		"sleep": "#!/bin/sh\nexit 0\n",
		"curl": `#!/bin/sh
while [ "$#" -gt 0 ]; do
  case "$1" in -o) shift; artifact="$1";; --continue-at) shift; test "$1" = - || exit 99;; esac
  shift
done
if [ ! -f "$HOME/recover" ]; then
  printf partial > "$artifact"
  exit 56
fi
test "$(cat "$artifact")" = partial || exit 98
printf complete > "$artifact"
printf 206
`,
		"sha256sum": "#!/bin/sh\nread checksum artifact\ntest \"$(cat \"$artifact\")\" = complete\n",
	}
	for name, body := range commands {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0755); err != nil {
			t.Fatal(err)
		}
	}
	run := func() ([]byte, error) {
		cmd := guestToolShell(t, dir, ToolInstallPrelude(), `cage_download_tool https://example.invalid/tool pinned "$HOME/package"`)
		return cmd.CombinedOutput()
	}
	if out, err := run(); err == nil || !strings.Contains(string(out), "partial data is saved") {
		t.Fatalf("%v %s", err, out)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "package.part")); err != nil || string(data) != "partial" {
		t.Fatal("partial lost", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "recover"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := run(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "package")); err != nil || string(data) != "complete" {
		t.Fatal("not published", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "package.part")); !os.IsNotExist(err) {
		t.Fatal("partial left after success")
	}
}

func TestGuestManifestInterruptedStartThenRetryPublishesManifest(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the start script runs in the Linux guest")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	dir := t.TempDir()
	etcDir := filepath.Join(dir, "etc")
	if err := os.MkdirAll(etcDir, 0700); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(etcDir, "components.json")
	if err := os.WriteFile(manifestPath, []byte(`{"protocol":1,"revision":"stale"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sudo"), []byte("#!/bin/sh\nexec \"$@\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	started := filepath.Join(dir, "body-started")
	interrupted := strings.ReplaceAll(markGuestStart("touch \"$STARTED_FLAG\"; sleep 30"), "/etc/claude-cage/components.json", manifestPath)
	cmd := exec.Command("bash", "-c", interrupted)
	cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "STARTED_FLAG="+started)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			t.Fatal("guest start body did not begin")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	if data, err := os.ReadFile(manifestPath); err != nil || string(data) != `{"protocol":1,"revision":"stale"}` {
		t.Fatalf("SIGKILL lost the old manifest: %s %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(etcDir, "components.updating")); err != nil {
		t.Fatalf("SIGKILL lost the recovery marker: %v", err)
	}
	retry := strings.ReplaceAll(markGuestStart("printf recovered"), "/etc/claude-cage/components.json", manifestPath)
	retryCmd := exec.Command("bash", "-c", retry)
	retryCmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"))
	if out, err := retryCmd.CombinedOutput(); err != nil {
		t.Fatalf("retry after SIGKILL failed: %v %s", err, out)
	}
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var got GuestManifest
	if err := json.Unmarshal(raw, &got); err != nil || !got.Current() {
		t.Fatalf("republished manifest invalid: %q %v", raw, err)
	}
	entries, err := os.ReadDir(etcDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("unexpected temp files left in manifest dir: %v %v", entries, err)
	}
}

func TestGuestStartRecoversFromTruncatedGuestFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the start script runs in the Linux guest")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	// 1. code-server.yaml and browser-password guard against empty/truncated files.
	guardStart := strings.Index(guestStart, `mkdir -p "$HOME/.config/claude-cage"`)
	guardEnd := strings.Index(guestStart, `sudo install -d -o cage-browser`)
	if guardStart < 0 || guardEnd <= guardStart {
		t.Fatal("credential guard section not found in guest-start.sh")
	}
	guardScript := "set -euo pipefail\n" + guestStart[guardStart:guardEnd]
	for name, badYAML := range map[string]string{"empty": "", "truncated": "auth: password\n"} {
		t.Run("credentials-"+name, func(t *testing.T) {
			home := t.TempDir()
			cfgDir := filepath.Join(home, ".config", "claude-cage")
			if err := os.MkdirAll(cfgDir, 0700); err != nil {
				t.Fatal(err)
			}
			yamlPath := filepath.Join(cfgDir, "code-server.yaml")
			passPath := filepath.Join(cfgDir, "browser-password")
			if err := os.WriteFile(yamlPath, []byte(badYAML), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(passPath, nil, 0600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("bash", "-c", guardScript)
			cmd.Env = append(os.Environ(), "HOME="+home)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, out)
			}
			yamlBytes, err := os.ReadFile(yamlPath)
			if err != nil || !strings.Contains(string(yamlBytes), "password: ") {
				t.Fatalf("code-server.yaml not recovered: %q %v", yamlBytes, err)
			}
			passBytes, err := os.ReadFile(passPath)
			if err != nil || len(strings.TrimSpace(string(passBytes))) != 8 {
				t.Fatalf("browser-password not recovered: %q %v", passBytes, err)
			}
			// Re-entry preserves valid credentials.
			cmd2 := exec.Command("bash", "-c", guardScript)
			cmd2.Env = append(os.Environ(), "HOME="+home)
			if out, err := cmd2.CombinedOutput(); err != nil {
				t.Fatalf("re-entry: %v %s", err, out)
			}
			if again, _ := os.ReadFile(yamlPath); string(again) != string(yamlBytes) {
				t.Fatal("re-entry overwrote valid code-server.yaml")
			}
			if entries, _ := os.ReadDir(cfgDir); len(entries) != 2 {
				t.Fatalf("temp files left behind: %v", entries)
			}
		})
	}

	// 2. PYCONTROL recovers truncated/corrupt browser-control.json and preserves valid token.
	ctrlStart := strings.Index(guestStart, "import json, os, secrets, grp, tempfile")
	if ctrlStart < 0 {
		t.Fatal("PYCONTROL block not found")
	}
	ctrlEnd := strings.Index(guestStart[ctrlStart:], "\nPYCONTROL")
	if ctrlEnd < 0 {
		t.Fatal("PYCONTROL block not found")
	}
	ctrlScript := guestStart[ctrlStart : ctrlStart+ctrlEnd]
	ctrlScript = strings.ReplaceAll(ctrlScript, `Path('/etc/claude-cage/browser-control.json')`, `Path(os.environ["CTRL_PATH"])`)
	ctrlScript = strings.ReplaceAll(ctrlScript, `Path('/etc/claude-cage/display-scale')`, `Path(os.environ["SCALE_PATH"])`)
	ctrlScript = strings.ReplaceAll(ctrlScript, "grp.getgrnam('cage-browser').gr_gid", "None")
	for _, tc := range []struct {
		name      string
		existing  string
		wantToken string
	}{
		{"empty", "", ""},
		{"truncated", `{"token":"abc`, ""},
		{"wrong-type", `[]`, ""},
		{"valid-preserved", `{"token":"keep-existing-token"}`, "keep-existing-token"},
	} {
		t.Run("browser-control-"+tc.name, func(t *testing.T) {
			dir := t.TempDir()
			home := filepath.Join(dir, "home")
			etcDir := filepath.Join(dir, "etc")
			if err := os.MkdirAll(filepath.Join(home, ".config", "claude-cage"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(etcDir, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(home, ".config", "claude-cage", "code-server.yaml"), []byte("auth: password\npassword: editor-secret\n"), 0600); err != nil {
				t.Fatal(err)
			}
			ctrlPath := filepath.Join(etcDir, "browser-control.json")
			scalePath := filepath.Join(etcDir, "display-scale")
			if err := os.WriteFile(ctrlPath, []byte(tc.existing), 0600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("python3", "-c", ctrlScript)
			cmd.Env = append(os.Environ(),
				"CAGE_DISPLAY_SCALE=2",
				"CAGE_WORKSPACE=/work",
				"CAGE_USER_HOME="+home,
				"CTRL_PATH="+ctrlPath,
				"SCALE_PATH="+scalePath,
			)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, out)
			}
			raw, err := os.ReadFile(ctrlPath)
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				Token          string `json:"token"`
				Workspace      string `json:"workspace"`
				EditorPassword string `json:"editorPassword"`
			}
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatalf("invalid browser-control.json: %q %v", raw, err)
			}
			if got.Token == "" || got.Workspace != "/work" || got.EditorPassword != "editor-secret" {
				t.Fatalf("unexpected browser-control.json: %+v", got)
			}
			if tc.wantToken != "" && got.Token != tc.wantToken {
				t.Fatalf("valid token replaced: got %q want %q", got.Token, tc.wantToken)
			}
			if entries, _ := os.ReadDir(etcDir); len(entries) != 2 {
				t.Fatalf("temp files left in etcDir: %v", entries)
			}
		})
	}

	// 3. PYCODE recovers truncated/corrupt Chromium Preferences atomically.
	prefStart := strings.Index(guestStart, "import json, os\nfrom pathlib import Path\np = Path.home()")
	if prefStart < 0 {
		t.Fatal("PYCODE block not found")
	}
	prefEnd := strings.Index(guestStart[prefStart:], "\nPYCODE")
	if prefEnd < 0 {
		t.Fatal("PYCODE block not found")
	}
	prefScript := strings.Replace(guestStart[prefStart:prefStart+prefEnd], "Path.home()", `Path(os.environ["FIXTURE"])`, 1)
	for name, corrupt := range map[string]string{"empty": "", "truncated": `{"intl":`, "wrong-type": `"bad"`} {
		t.Run("preferences-"+name, func(t *testing.T) {
			dir := t.TempDir()
			prof := filepath.Join(dir, "profile", "Default")
			if err := os.MkdirAll(prof, 0700); err != nil {
				t.Fatal(err)
			}
			prefs := filepath.Join(prof, "Preferences")
			if err := os.WriteFile(prefs, []byte(corrupt), 0600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("python3", "-c", prefScript)
			cmd.Env = append(os.Environ(), "FIXTURE="+dir, "CAGE_LANGUAGE=en-US")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, out)
			}
			raw, err := os.ReadFile(prefs)
			if err != nil || !json.Valid(raw) {
				t.Fatalf("preferences not recovered: %q %v", raw, err)
			}
			entries, err := os.ReadDir(prof)
			if err != nil {
				t.Fatal(err)
			}
			if corrupt == "" {
				if len(entries) != 1 {
					t.Fatalf("unexpected files after repairing empty preferences: %v", entries)
				}
				return
			}
			if len(entries) != 2 || !strings.HasPrefix(entries[1].Name(), "Preferences.corrupt-") {
				t.Fatalf("missing backup of damaged preferences: %v", entries)
			}
			backup, err := os.ReadFile(filepath.Join(prof, entries[1].Name()))
			if err != nil || string(backup) != corrupt {
				t.Fatalf("damaged preferences backup differs from the original: %v", err)
			}
		})
	}
}

func TestClaudeCLIPostInstallVersion(t *testing.T) {
	for _, mode := range []string{"correct", "missing", "mismatch", "broken", "personal", "retired", "foreign", "retry-failed", "pending"} {
		t.Run(mode, func(t *testing.T) {
			// Use an isolated home, no real registry access and no host CLI.
			script := ToolInstallPrelude() + `
export HOME="$PWD"
if [ "$MODE" = personal ]; then mkdir -p "$HOME/.local/bin"; echo personal > "$HOME/.local/bin/claude"; fi
dpkg() { if [ "$1" = --print-architecture ]; then echo arm64; else return 1; fi; }
claude() { if [ "$MODE" = pending ]; then echo 9.8.7; else echo 1.0.0; fi; }
if [ "$MODE" = pending ]; then
  mkdir -p "$HOME/.cache/workbench/claude-install/pending"
  dpkg() { if [ "$1" = --print-architecture ]; then echo arm64; else return 0; fi; }
fi
jq() { if [ "$1" = -e ]; then grep -q '@anthropic-ai/claude-code' "$3"; else cat; fi; }
flock() { :; }
# Use the common BSD/GNU interface in the guest installation helper.
realpath() { [ "$#" = 1 ] || return 64; command realpath "$1"; }
mv() { [ "$1" != -T ] || return 64; command mv "$@"; }
mktemp() {
  if [ "$#" = 0 ]; then
    printf "%s\n" "$HOME/temporary log's copy"
  else
    command mktemp "$@"
  fi
}
cage_cache_claude() { :; }
cage_configure_claude_npm_prefix() { :; }
npm() {
  case "$1" in
    view) echo 9.8.7 ;;
    install)
      if [ "$MODE" = missing ]; then return 0; fi
      case "$MODE" in
        retired|foreign|retry-failed)
          scope="$HOME/.local/lib/node_modules/@anthropic-ai"
          dest="$scope/.claude-code-A1B2C3D4"
          if [ ! -f "$HOME/attempt" ]; then
            touch "$HOME/attempt"
            mkdir -p "$dest"
            if [ "$MODE" = foreign ]; then echo other; else echo @anthropic-ai/claude-code; fi > "$dest/package.json"
            printf 'npm error code ENOTEMPTY\nnpm error syscall rename\nnpm error path %s/claude-code\nnpm error dest %s\n' "$scope" "$dest" >&2
            return 91
          fi
          [ "$MODE" != retry-failed ] && [ ! -e "$dest" ] || return 92 ;;
      esac
      mkdir -p "$HOME/.local/bin"
      cat > "$HOME/.local/bin/claude" <<'EOF'
#!/bin/sh
[ "$DISABLE_AUTOUPDATER" = 1 ] && [ "$1" = --version ] || exit 2
if [ "$MODE" = mismatch ]; then echo 9.8.6; else echo '9.8.7 (Claude Code)'; fi
if [ "$MODE" = broken ]; then exit 1; fi
EOF
      chmod +x "$HOME/.local/bin/claude" ;;
    *) return 1 ;;
  esac
}
cage_install_tool claude
`
			cmd := exec.Command("bash", "-s")
			cmd.Stdin = strings.NewReader(script)
			cmd.Dir = t.TempDir()
			cmd.Env = append(os.Environ(), "MODE="+mode)
			out, err := cmd.CombinedOutput()
			if _, logErr := os.Stat(filepath.Join(cmd.Dir, "temporary log's copy")); !os.IsNotExist(logErr) {
				t.Fatalf("npm log retained: %v", logErr)
			}
			if mode == "personal" {
				data, _ := os.ReadFile(filepath.Join(cmd.Dir, ".local", "bin", "claude"))
				if string(data) != "personal\n" || err == nil {
					t.Fatalf("unmanaged command overwritten or accepted: %v", err)
				}
				return
			}
			if mode == "foreign" || mode == "retry-failed" {
				_, statErr := os.Stat(filepath.Join(cmd.Dir, ".local/lib/node_modules/@anthropic-ai/.claude-code-A1B2C3D4/package.json"))
				if err == nil || statErr != nil {
					t.Fatalf("old package not retained: %v %v %s", err, statErr, out)
				}
				return
			}
			if mode == "pending" || mode == "retired" || mode == "correct" {
				if _, statErr := os.Stat(filepath.Join(cmd.Dir, ".cache/workbench/claude-install/pending")); err != nil || !os.IsNotExist(statErr) {
					t.Fatalf("recovery failed: %v %v %s", err, statErr, out)
				}
				if _, err := os.Stat(filepath.Join(cmd.Dir, ".local/bin/claude")); err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || (err != nil && !strings.Contains(string(out), "安装验证失败")) {
				t.Fatalf("unexpected result: %v, %s", err, out)
			}
		})
	}
}
