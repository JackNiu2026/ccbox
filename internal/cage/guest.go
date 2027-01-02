package cage

import (
	"al.essio.dev/pkg/shellescape"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/sylvinus/agent-vm/internal/diagnostics"
	"github.com/sylvinus/agent-vm/internal/version"
	gpudisplay "github.com/sylvinus/agent-vm/scripts/gpu-display"
)

//go:embed guest-setup.sh
var guestDependencies string

//go:embed tailnet-client.mjs
var tailnetClient string

func tailnetClientScript() string {
	return "sudo tee /usr/local/lib/tailnet-client.mjs >/dev/null <<'CAGE_TAILNET_CLIENT'\n" + tailnetClient + "\nCAGE_TAILNET_CLIENT\n"
}

//go:embed ubuntu-browser.sh
var ubuntuBrowser string

//go:embed guest-services.sh
var guestServices string

//go:embed guest-wait-services.py
var guestWaitServices string

//go:embed claude-account.py
var claudeAccountHelper string

//go:embed client_runtime.py
var ClientRuntimeHelper string

func clientRuntimeScript() string {
	return "sudo tee /usr/local/bin/client_runtime.py >/dev/null <<'CLIENT_RUNTIME'\n" + ClientRuntimeHelper + "\nCLIENT_RUNTIME\nsudo chmod 0644 /usr/local/bin/client_runtime.py\n"
}

func claudeAccountScript() string {
	return clientRuntimeScript() +
		"sudo tee /usr/local/bin/cage-claude-account >/dev/null <<'CAGE_CLAUDE_ACCOUNT'\n" + claudeAccountHelper + "\nCAGE_CLAUDE_ACCOUNT\nsudo chmod 0755 /usr/local/bin/cage-claude-account\n" +
		`sudo install -d -m 0755 /usr/local/lib/cage-claude-bin
sudo tee /usr/local/lib/cage-claude-bin/claude >/dev/null <<'CAGE_CLAUDE_SHIM'
#!/bin/sh
exec /usr/local/bin/cage-claude-account run "$CAGE_CLAUDE_ACCOUNT_ID" "$@"
CAGE_CLAUDE_SHIM
sudo chmod 0755 /usr/local/lib/cage-claude-bin/claude
`
}

//go:embed guest-audio.sh
var guestAudio string

//go:embed guest-audio-input.py
var guestAudioInput string

func guestAudioScript() string {
	return "sudo tee /usr/local/bin/cage-audio-input >/dev/null <<'CAGE_AUDIO_INPUT'\n" + guestAudioInput +
		"\nCAGE_AUDIO_INPUT\nsudo chmod 0755 /usr/local/bin/cage-audio-input\n" + guestAudio
}

//go:embed guest-units.sh
var guestUnits string

//go:embed guest-memory.sh
var guestMemory string

//go:embed novnc-patch.py
var novncPatch string

//go:embed clipboard.js
var clipboardJS string

//go:embed browser-vault.mjs
var browserVault string

//go:embed browser-assist.mjs
var browserAssist string

//go:embed browser-inline.mjs
var browserInline string

//go:embed browser-platform.mjs
var browserPlatform string

//go:embed browser-agent.mjs
var browserAgent string

//go:embed browser-history.mjs
var browserHistory string

//go:embed browser-visibility.mjs
var browserVisibility string

//go:embed browser-wheel.mjs
var browserWheel string

//go:embed display-density.mjs
var displayDensity string

//go:embed display-governor.py
var displayGovernor string

func displayGovernorScript() string {
	return "sudo tee /usr/local/bin/cage-display-governor >/dev/null <<'CAGE_DISPLAY_GOVERNOR'\n" + displayGovernor + "\nCAGE_DISPLAY_GOVERNOR\nsudo chmod 0755 /usr/local/bin/cage-display-governor\n"
}

//go:embed browser-phone.mjs
var phoneBrowser string

//go:embed browser-phone-network.mjs
var phoneBrowserNetwork string

//go:embed browser-private.mjs
var browserPrivate string

//go:embed browser-cookies.mjs
var browserCookies string

//go:embed browser-extensions.mjs
var browserExtensions string

//go:embed browser-extension-archive.py
var browserExtensionArchive string

//go:embed browser-clipboard.mjs
var browserClipboard string

//go:embed split-extension/manifest.json
var splitManifest string

//go:embed split-extension/control.html
var splitPage string

//go:embed split-extension/settings.html
var browserSettingsPage string

//go:embed split-extension/control.js
var splitControl string

func splitExtensionScript() string {
	return "split_directory=/usr/local/lib/cage-split\nif cage_is_ubuntu; then split_directory=/var/snap/chromium/common/workbench-extension; fi\nsudo install -d -m 0755 \"$split_directory\"\n" +
		"sudo tee \"$split_directory\"/manifest.json >/dev/null <<'CAGE_MANIFEST'\n" + splitManifest + "\nCAGE_MANIFEST\n" +
		"sudo tee \"$split_directory\"/control.html >/dev/null <<'CAGE_HTML'\n" + splitPage + "\nCAGE_HTML\n" +
		"sudo tee \"$split_directory\"/settings.html >/dev/null <<'CAGE_SETTINGS_HTML'\n" + browserSettingsPage + "\nCAGE_SETTINGS_HTML\n" +
		"sudo tee \"$split_directory\"/control.js >/dev/null <<'CAGE_CONTROL'\n" + splitControl + "\nCAGE_CONTROL\n"
}

func inlineBrowserScript() string {
	return "sudo tee /usr/local/lib/browser-inline.mjs >/dev/null <<'CCBOX_INLINE'\n" + browserInline + "\nCCBOX_INLINE\n"
}

func browserClipboardScript() string {
	return sharedClipboardScript() + inlineBrowserScript() +
		"sudo tee /usr/local/lib/browser-assist.mjs >/dev/null <<'CAGE_BROWSER_ASSIST'\n" + browserAssist + "\nCAGE_BROWSER_ASSIST\n" + "sudo tee /usr/local/lib/browser-clipboard.mjs >/dev/null <<'CAGE_BROWSER_CLIPBOARD'\n" + browserClipboard + "\nCAGE_BROWSER_CLIPBOARD\n"
}

//go:embed browser-audit.mjs
var browserAudit string

//go:embed device-observation.mjs
var deviceObservation string

func deviceObservationScript() string {
	return "sudo tee /usr/local/lib/device-observation.mjs >/dev/null <<'CAGE_DEVICE_OBSERVATION'\n" + deviceObservation + "\nCAGE_DEVICE_OBSERVATION\n"
}

//go:embed browser-downloads.mjs
var browserDownloads string

//go:embed browser-uploads.mjs
var browserUploads string

//go:embed editor-migrate.py
var editorMigrate string

//go:embed save-download.py
var saveDownload string

//go:embed image-input.py
var imageInput string

//go:embed desktop-files.py
var desktopFiles string

// DesktopFileReceiver shares the same bounded attachment writer with native
// guests. Its --save-file mode uses only Python's standard library.
func DesktopFileReceiver() string { return desktopFiles }

//go:embed desktop-downloads.py
var desktopDownloads string

//go:embed native-ime.py
var nativeIME string

//go:embed native-ime-session.sh
var nativeIMESession string

//go:embed native-input.mjs
var nativeInputClient string

func nativeInputScript() string {
	return "\nsudo tee /usr/local/bin/cage-native-input >/dev/null <<'CAGE_NATIVE_INPUT'\n" + nativeIME + "\nCAGE_NATIVE_INPUT\nsudo chmod 0755 /usr/local/bin/cage-native-input\n" +
		"sudo tee /usr/local/bin/cage-input-session >/dev/null <<'CAGE_INPUT_SESSION'\n" + nativeIMESession + "\nCAGE_INPUT_SESSION\nsudo chmod 0755 /usr/local/bin/cage-input-session\n" +
		"sudo tee /usr/local/lib/native-input.mjs >/dev/null <<'CAGE_INPUT_CLIENT'\n" + nativeInputClient + "\nCAGE_INPUT_CLIENT\n" +
		"printf 'cage-browser ALL=(cage) NOPASSWD: /usr/local/bin/cage-native-input --request, /usr/local/bin/cage-native-input --relay\\n' | sudo tee /etc/sudoers.d/cage-input >/dev/null\nsudo chmod 0440 /etc/sudoers.d/cage-input\n"
}

func fileInputScript() string {
	return "\nsudo tee /usr/local/bin/cage-desktop-files >/dev/null <<'CAGE_DESKTOP_FILES'\n" + desktopFiles + "\nCAGE_DESKTOP_FILES\nsudo chmod 0755 /usr/local/bin/cage-desktop-files\n" +
		"sudo tee /usr/local/lib/cage-desktop-downloads.py >/dev/null <<'CAGE_DESKTOP_DOWNLOADS'\n" + desktopDownloads + "\nCAGE_DESKTOP_DOWNLOADS\n" +
		"sudo tee /usr/local/bin/cage-save-download >/dev/null <<'CAGE_DESKTOP_DOWNLOAD_COPY'\n" + saveDownload + "\nCAGE_DESKTOP_DOWNLOAD_COPY\nsudo chmod 0755 /usr/local/bin/cage-save-download\n"
}

func imageInputScript() string {
	return nativeInputScript() + fileInputScript() + "\nsudo tee /usr/local/bin/cage-image-input >/dev/null <<'CAGE_IMAGE_INPUT'\n" + imageInput + "\nCAGE_IMAGE_INPUT\nsudo chmod 0755 /usr/local/bin/cage-image-input\n"
}

func phoneBrowserScript() string {
	return "\nsudo tee /usr/local/lib/browser-phone.mjs >/dev/null <<'CAGE_PHONE_BROWSER'\n" + phoneBrowser + "\nCAGE_PHONE_BROWSER\n" +
		"sudo tee /usr/local/lib/browser-phone-network.mjs >/dev/null <<'CAGE_PHONE_NETWORK'\n" + phoneBrowserNetwork + "\nCAGE_PHONE_NETWORK\n"
}

func browserHistoryScript() string {
	return "sudo tee /usr/local/lib/browser-history.mjs >/dev/null <<'CAGE_BROWSER_HISTORY'\n" + browserHistory + "\nCAGE_BROWSER_HISTORY\n"
}

func browserServices() string {
	return deviceObservationScript() + "sudo tee /usr/local/lib/browser-platform.mjs >/dev/null <<'CAGE_BROWSER_PLATFORM'\n" + browserPlatform + "\nCAGE_BROWSER_PLATFORM\n" + browserHistoryScript() + "sudo tee /usr/local/lib/cage-wait-services.py >/dev/null <<'CAGE_WAIT_SERVICES'\n" + guestWaitServices + "\nCAGE_WAIT_SERVICES\n" + toolInstallFunctions() + "\n" + tailnetClientScript() + "sudo tee /usr/local/lib/browser-visibility.mjs >/dev/null <<'CAGE_BROWSER_VISIBILITY'\n" + browserVisibility + "\nCAGE_BROWSER_VISIBILITY\nsudo tee /usr/local/lib/browser-wheel.mjs >/dev/null <<'CAGE_BROWSER_WHEEL'\n" + browserWheel + "\nCAGE_BROWSER_WHEEL\nsudo tee /usr/local/lib/display-density.mjs >/dev/null <<'CAGE_DISPLAY_DENSITY'\n" + displayDensity + "\nCAGE_DISPLAY_DENSITY\n" + displayGovernorScript() + PhoneDesktopProvisionScript() + phoneBrowserScript() + "\nsudo tee /usr/local/lib/browser-extensions.mjs >/dev/null <<'CAGE_BROWSER_EXTENSIONS'\n" + browserExtensions + "\nCAGE_BROWSER_EXTENSIONS\n" + "\nsudo tee /usr/local/lib/browser-extension-archive.py >/dev/null <<'CAGE_EXTENSION_ARCHIVE'\n" + browserExtensionArchive + "\nCAGE_EXTENSION_ARCHIVE\n" + "\nsudo tee /usr/local/lib/browser-private.mjs >/dev/null <<'CAGE_BROWSER_PRIVATE'\n" + browserPrivate + "\nCAGE_BROWSER_PRIVATE\n" + "\nsudo tee /usr/local/lib/browser-cookies.mjs >/dev/null <<'CAGE_BROWSER_COOKIES'\n" + browserCookies + "\nCAGE_BROWSER_COOKIES\n" + "\nsudo tee /usr/local/lib/browser-vault.mjs >/dev/null <<'CAGE_BROWSER_VAULT'\n" + browserVault + "\nCAGE_BROWSER_VAULT\n" + guestUnits + "\n" + guestMemory + "\n" + guestDiagnostics() + guestAudioScript() + "\n" + guestOpenScript() + splitExtensionScript() + browserClipboardScript() + imageInputScript() + "\nsudo tee /usr/local/lib/browser-uploads.mjs >/dev/null <<'CAGE_BROWSER_UPLOADS'\n" + browserUploads + "\nCAGE_BROWSER_UPLOADS\n" + guestServices + "\nsudo tee /usr/local/lib/browser-downloads.mjs >/dev/null <<'CAGE_BROWSER_DOWNLOADS'\n" + browserDownloads + "\nCAGE_BROWSER_DOWNLOADS\n" + "\nsudo tee /usr/local/bin/cage-editor-migrate >/dev/null <<'CAGE_EDITOR_MIGRATE'\n" + editorMigrate + "\nCAGE_EDITOR_MIGRATE\nsudo chmod 0755 /usr/local/bin/cage-editor-migrate\n" + "\nsudo tee /usr/local/lib/browser-audit.mjs >/dev/null <<'CAGE_BROWSER_AUDIT'\n" + browserAudit + "\nCAGE_BROWSER_AUDIT\n" + "\nsudo tee /usr/local/lib/cage-browser-agent.mjs >/dev/null <<'CAGE_BROWSER_AGENT'\n" + browserAgent + "\nCAGE_BROWSER_AGENT\n" + "sudo tee /usr/local/bin/cage-save-download >/dev/null <<'CAGE_DOWNLOAD_HELPER'\n" + saveDownload + "\nCAGE_DOWNLOAD_HELPER\nsudo chmod 0755 /usr/local/bin/cage-save-download\nprintf 'cage-browser ALL=(root) NOPASSWD: /usr/local/bin/cage-save-download *\\n' | sudo tee /etc/sudoers.d/cage-download >/dev/null\nsudo chmod 0440 /etc/sudoers.d/cage-download\n" + "\nsudo python3 - \"$cage_novnc_root\" <<'CAGE_NOVNC_PATCH'\n" + novncPatch + "\nCAGE_NOVNC_PATCH\n" + "\nsudo tee \"$cage_novnc_root/cage-clipboard.js\" >/dev/null <<'CAGE_CLIPBOARD_JS'\n" + clipboardJS + "\nCAGE_CLIPBOARD_JS\n" + `sudo python3 - <<'PYCODE'
from pathlib import Path
import re
p = Path("/usr/share/novnc/vnc.html")
s = p.read_text()
tag = '<script type="module" src="cage-clipboard.js?cage=8"></script>'
pattern = r'<script type="module" src="cage-clipboard\.js(?:\?cage=\d+)?"></script>'
if re.search(pattern, s):
    s = re.sub(pattern, lambda _: tag, s)
else:
    s = s.replace("</body>", tag + "\n</body>")
p.write_text(s)
PYCODE
`
}

// Keep the installed component protocol independent of how the initial
// packages are supplied. Only guard the package command, never the account
// setup that follows it. The online and container recipes are unchanged.
func initialDependencies() string {
	lines := strings.Split(guestDependencies, "\n")
	for i, line := range lines {
		if _, packages, ok := strings.Cut(line, " apt-get install -y --no-install-recommends "); ok && strings.HasPrefix(line, "sudo env ") {
			lines[i] = "if [ -f /usr/local/share/ccbox/offline-v1 ]; then\n" +
				"  for package in " + packages + "; do\n" +
				"    dpkg-query -W -f='${Status}' \"$package\" | grep -qx 'install ok installed' || { echo \"Incomplete CCBox image: $package\" >&2; exit 1; }\n" +
				"  done\nelse\nccbox_required_package install " + strings.Replace(line, "sudo env ", "sudo env LC_ALL=C ", 1) + "\nfi"
		}
	}
	// xdg-mime needs the browser user's config directory before Chromium
	// has run for the first time. Never create it as root.
	return strings.Join(lines, "\n") + "\nsudo -H -u cage-browser mkdir -p -m 700 /home/cage-browser/.config\n"
}

var GuestSetup = APTBootstrapScript + "\n" + initialDependencies() + "\n" + browserServices()

//go:embed editor-theme.json
var editorTheme string

//go:embed guest-start.sh
var guestStart string

//go:embed guest-env.sh
var guestEnv string

//go:embed tool-versions.env
var toolVersions string

// LiteMisePin shares the exact npm release and per-architecture digest
// checked again by cage_seed_lite_mise inside a new Debian guest.
func LiteMisePin(arch string) (version, checksum string) {
	for _, line := range strings.Split(toolVersions, "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		switch key {
		case "CAGE_MISE_VERSION":
			version = value
		case "CAGE_MISE_NPM_" + strings.ToUpper(arch) + "_SHA256":
			checksum = value
		}
	}
	return
}

//go:embed tool-download.py
var toolDownload string

//go:embed guest-tools.sh
var guestTools string

//go:embed debian-mirrors.sh
var DebianMirrorsScript string

//go:embed apt-wait.sh
var packageWait string

//go:embed apt-bootstrap.sh
var aptBootstrap string

// APTBootstrapScript preserves the temporary maintenance proxy through sudo.
var APTBootstrapScript = "set -e\nsudo env APT_CONFIG=\"${CAGE_APT_CONFIG:-/dev/null}\" sh -se <<'CAGE_APT_BOOTSTRAP'\n" + packageWait + "\n" + aptBootstrap + "\nCAGE_APT_BOOTSTRAP\n" + packageWait + "\n"

// DebianPrepareScript runs before Lima's own dependency installation as well
// as Cage setup. Its version check also covers previously created guests.
var DebianPrepareScript = "#!/bin/sh\n" + APTBootstrapScript + "\n" + DebianMirrorsScript

//go:embed chromium-download.py
var chromiumDownload string

func toolInstallFunctions() string {
	return toolVersions + `
cage_curl_download() {
  python3 - "$@" <<'CAGE_DOWNLOAD_IDLE'
` + toolDownload + `
CAGE_DOWNLOAD_IDLE
}
` + guestTools + "\n" + ubuntuBrowser
}

func ToolInstallPrelude() string {
	return toolInstallFunctions() + `
cage_cache_chromium() {
  local status=0
  sudo env APT_CONFIG="${CAGE_APT_CONFIG:-}" CAGE_SETUP_PROGRESS="${CAGE_SETUP_PROGRESS:-}" /usr/bin/python3 -I - "$@" <<'CAGE_CHROMIUM_DOWNLOAD' || status=$?
` + chromiumDownload + `
CAGE_CHROMIUM_DOWNLOAD
  if (( status >= 128 )); then return "$status"; fi
  if (( status != 0 )); then echo 'Chromium mirror prefetch unavailable; continuing with APT.' >&2; fi
}
`
}

func RequiredToolVersions() map[string]string {
	result := map[string]string{"chromium": "Debian security repository / Ubuntu Chromium latest/stable"}
	for _, line := range strings.Split(toolVersions, "\n") {
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch key {
		case "CAGE_CODE_SERVER_VERSION":
			result["code_server"] = value
		case "CAGE_MISE_VERSION":
			result["mise"] = value
		case "CAGE_GH_VERSION":
			result["gh"] = value
		}
	}
	result["claude"] = "官方最新版（下载时解析）"
	return result
}

func ToolsUpdateScript() string {
	return "set -euo pipefail\nexport PATH=\"$HOME/.local/bin:$PATH\"\n" + packageWait + `
ccbox_wait_package sudo env LC_ALL=C DEBIAN_FRONTEND=noninteractive dpkg --configure -a </dev/null || {
  status=$?
  printf 'APT_FAILED exit=%s command=dpkg --configure -a\n' "$status" >&2
  exit "$status"
}
` + APTBootstrapScript + ToolInstallPrelude() + `
ccbox_required_package update sudo env LC_ALL=C DEBIAN_FRONTEND=noninteractive APT_CONFIG="${CAGE_APT_CONFIG:-/dev/null}" apt-get update </dev/null
cage_install_chromium
ccbox_wait_package sudo env LC_ALL=C DEBIAN_FRONTEND=noninteractive APT_CONFIG="${CAGE_APT_CONFIG:-/dev/null}" apt-get install -y --no-install-recommends python3-xlib </dev/null || echo 'python3-xlib is unavailable; displays keep their full refresh rate.' >&2
ccbox_wait_package sudo env LC_ALL=C DEBIAN_FRONTEND=noninteractive APT_CONFIG="${CAGE_APT_CONFIG:-/dev/null}" apt-get install -y --no-install-recommends xsettingsd </dev/null || echo 'xsettingsd is unavailable; displays keep their configured density.' >&2
cage_install_tool mise
cage_install_tool gh
cage_install_tool code-server
cage_install_tool claude
printf 'CCBox tool packages are ready; applying browser and editor components.\n'
`
}

func (c Config) EnvironmentScript() string {
	return c.regionVariables() + guestEnv
}

func (c Config) regionVariables() string {
	return fmt.Sprintf("export CAGE_TZ=%s\nexport CAGE_LOCALE=%s\nexport CAGE_LANGUAGE=%s\n", shellescape.Quote(c.Timezone), shellescape.Quote(c.Locale), shellescape.Quote(c.BrowserLanguage))
}

func (c Config) StartScript() string {
	// The first start can overlap Chromium's profile creation and a systemd
	// restart on slow CPUs. Retry only the read-only probes. Keep the installed
	// scripts, manifest digest and subsequent resume path unchanged.
	const probe = "sudo python3 /usr/local/lib/cage-wait-services.py"
	const initialProbe = `if [[ -f /usr/local/share/ccbox/offline-v1 && ! -e /etc/claude-cage/components.json ]]; then
  for ccbox_health_attempt in 1 2 3; do
    if ` + probe + `; then break; fi
    if [[ "$ccbox_health_attempt" == 3 ]]; then exit 1; fi
  done
else
  ` + probe + ` --cold
fi`
	body := c.EnvironmentScript() + "\n" + strings.Replace(componentStartScript(), "\n"+probe+"\n", "\n"+initialProbe+"\n", 1)
	script := c.GuestProfile.Linux(markGuestStart(body))
	const start = "sudo systemctl restart cage-display cage-window-manager cage-browser cage-webvnc"
	const clearOverlay = `if [ -f /run/systemd/system/cage-browser.service.d/ccbox-translation.conf ]; then
  sudo rm -f -- /run/systemd/system/cage-browser.service.d/ccbox-translation.conf
  sudo systemctl daemon-reload
fi
`
	return strings.Replace(script, start, clearOverlay+c.displayPrelude()+start, 1)
}

// A saved, explicit rendering policy wins over automatic selection.
func (c Config) automaticDisplay() bool {
	p := c.GuestProfile
	return p == nil || (p.GPUBackend != "virgl" && p.GraphicsBackend != "software" && p.WebGL != "disabled")
}

func (c Config) displayPrelude() string {
	if !c.automaticDisplay() {
		return ""
	}
	return gpudisplay.Prelude()
}

// ResumeScript starts only the installed units and applies changed regional
// settings. It leaves browser profiles and installed executables alone.
func (c Config) ResumeScript() string {
	region, _, _ := strings.Cut(guestEnv, "\n# Remove only the exact prompt")
	return c.regionVariables() + `set -eu
region_file=/etc/claude-cage/environment
if ! grep -Fxq "TZ=$CAGE_TZ" "$region_file" ||
   ! grep -Fxq "LANG=$CAGE_LOCALE" "$region_file" ||
   ! grep -Fxq "CAGE_LANGUAGE=$CAGE_LANGUAGE" "$region_file"; then
` + region + `
fi
` + c.displayPrelude() + `sudo systemctl reset-failed cage-display cage-window-manager cage-browser cage-webvnc cage-editor 2>/dev/null || true
if [ -f /etc/systemd/system/cage-editor.socket ]; then
  sudo systemctl reset-failed cage-editor.socket cage-editor-forward.service 2>/dev/null || true
  sudo systemctl start cage-editor.socket
  sudo systemctl start cage-display cage-window-manager cage-browser cage-webvnc
else
  sudo systemctl start cage-display cage-window-manager cage-browser cage-webvnc cage-editor
fi
sudo python3 /usr/local/lib/cage-wait-services.py
`
}

func (c Config) SetupScript() string {
	script := c.GuestProfile.Linux(GuestSetup)
	if c.automaticDisplay() {
		script += gpudisplay.Provision()
	}
	return script
}

func componentStartScript() string {
	return APTBootstrapScript + "\n" + claudeAccountScript() + browserServices() + "\nsudo tee /etc/claude-cage/editor-theme.json >/dev/null <<'CAGE_EDITOR_THEME'\n" + editorTheme + "\nCAGE_EDITOR_THEME\nif systemctl is-active --quiet cage-editor.socket; then sudo systemctl stop cage-editor.socket; fi\nif systemctl is-active --quiet cage-editor.service; then sudo systemctl stop cage-editor.service; fi\n" + guestStart
}

func markGuestStart(body string) string {
	manifest, _ := json.Marshal(RequiredGuestManifest())
	// Retain the last successful manifest and invalidate it until the new
	// components have started and the replacement is durable.
	return `set -euo pipefail
sudo python3 - <<'CAGE_COMPONENT_UPDATE'
from pathlib import Path
import os
p=Path('/etc/claude-cage/components.json').with_suffix('.updating')
p.parent.mkdir(parents=True,exist_ok=True)
with p.open('w') as f:
 f.flush();os.fsync(f.fileno())
directory=os.open(p.parent,os.O_RDONLY)
try: os.fsync(directory)
finally: os.close(directory)
CAGE_COMPONENT_UPDATE
(
` + body + `
)
sudo python3 - <<'CAGE_COMPONENT_MANIFEST'
from pathlib import Path
import os,tempfile
p=Path('/etc/claude-cage/components.json')
directory=os.open(p.parent,os.O_RDONLY)
name=None
try:
 fd,name=tempfile.mkstemp(prefix='.components-',dir=p.parent)
 with os.fdopen(fd,'w') as f:
  f.write(` + fmt.Sprintf("%q", string(manifest)) + `)
  os.chmod(name,0o644)
  f.flush();os.fsync(f.fileno())
 os.replace(name,p)
 os.fsync(directory)
 p.with_suffix('.updating').unlink()
 os.fsync(directory)
finally:
 if name is not None and os.path.exists(name): os.unlink(name)
 os.close(directory)
CAGE_COMPONENT_MANIFEST
`
}

type GuestManifest struct {
	Protocol   int    `json:"protocol"`
	Revision   string `json:"revision"`
	AppVersion string `json:"app_version"`
	Updating   bool   `json:"updating,omitempty"`
}

var guestRevision = sync.OnceValue(func() string {
	// The host supplies the current inline engine at launch. Its JS changes
	// must not invalidate an otherwise compatible environment.
	components := strings.Replace(componentStartScript(), inlineBrowserScript(), "", 1)
	payload := strings.Join([]string{"cage-guest-protocol-1", guestDependencies, guestEnv, components, ToolInstallPrelude()}, "\x00")
	revision := fmt.Sprintf("%x", sha256.Sum256([]byte(payload)))
	// Preserve the published 1.4.1 identity when only the inline engine is
	// excluded. Any other component change still produces a new revision.
	if revision == "6e36036d908386243e76f5a07068671f43758322dd989170bf90e3d0cfa367c2" {
		return "93bace504515850077064504ff504fafed51900583effb3e3830ac7d7d3507ae"
	}
	return revision
})

func RequiredGuestManifest() GuestManifest {
	return GuestManifest{Protocol: 1, Revision: guestRevision(), AppVersion: version.Version}
}

func (m GuestManifest) Current() bool {
	required := RequiredGuestManifest()
	return !m.Updating && m.Protocol == required.Protocol && m.Revision == required.Revision
}

// Only revisions with the same browser launcher and supporting libraries
// can load the bundled controller without replacing installed guest files.
var browserRuntimeSources = map[string][]string{
	"1.4.1": {prior141, sidebar141, inline141},
	"1.5.0": {inline141, platform150, account150},
}

const (
	account150  = "6cacbd4d5617f5339e8abd42d97310c79bacb6975056071506eb60f91845b863"
	platform150 = "aeeb564e0df565e783afeb989112ce9d1e450caff43025d0a20a87939737c1b2"
	inline141   = "93bace504515850077064504ff504fafed51900583effb3e3830ac7d7d3507ae"
	prior141    = "c3c1fd30b11bb1a10dc33b4279ec6d2befd9fa46363bead63235d0d656435858"
	sidebar141  = "7e7cc872da7369c79cfc0075dc8311808cc33a4e2b97232c4de53cb74d622013"
)

func (m GuestManifest) SupportsBrowserRuntime() bool {
	if m.Updating || m.Protocol != 1 {
		return false
	}
	for _, revision := range browserRuntimeSources[m.AppVersion] {
		if m.Revision == revision {
			return true
		}
	}
	return false
}

// These published guests use compatible helpers and tool prerequisites.
// Never install their replacements implicitly when attaching.
func (m GuestManifest) CanUpdateTools() bool {
	const shipped130 = "ceb8027396f595e159ad72f245fc5ba9e6b1017e97b6b819367dd29586d16baf"
	const shipped131 = "00680e4cbf0ed4a7f4262ec366cf4bcdd5b3a5d4db01fe75276f5c1bbd681575"
	const shipped140 = "6a488a73d64228a411dce3a6f75d9b05c7bf1a9c3afad1985ad9bd979569683d"
	const liteGPU140 = "6e6deb69f6bdebd3d71d49fa077ad5117653727bebb003b775d8cb71b4839a99"
	// ccbox-v1.4.0-build.2 and build.3 predate the optional /claude-reply
	// endpoint. Existing connections and tool prerequisites are unchanged.
	const unified140 = "bf2b3f1a71be93e518d6fe8b51d3a45d01c9208c0655782c00a2bb86f32c6421"
	// The 1.5.0 builds through 39f9b28 still used the 1.4.1 browser agent.
	return m.Current() || (!m.Updating && m.Protocol == 1 &&
		(m.SupportsBrowserRuntime() ||
			(m.AppVersion == "1.3.0" && m.Revision == shipped130) ||
			(m.AppVersion == "1.3.1" && m.Revision == shipped131) ||
			(m.AppVersion == "1.4.0" && (m.Revision == shipped140 || m.Revision == liteGPU140 || m.Revision == unified140))))
}

// These 0.20.0 builds use the same control protocol. Their existing disks can
// attach while newer guest features still require explicit component updates.
func (m GuestManifest) CanAttach() bool {
	const shipped0200 = "934074036b1e9f32d67b9b30c7cd0aa9a25481db88d51ec14c7189cf267f7f6e"
	const windowsPreview0200 = "490b498591785b10a317e3b479eb0e446fa8969d416c374f193b5617ffa73d9d"
	return m.CanUpdateTools() || (!m.Updating && m.Protocol == 1 && m.AppVersion == "0.20.0" &&
		(m.Revision == shipped0200 || m.Revision == windowsPreview0200))
}

func guestDiagnostics() string {
	return "sudo tee /usr/local/bin/cage-log-run >/dev/null <<'CAGE_LOG_RUN'\n" + diagnostics.GuestRunner() + "\nCAGE_LOG_RUN\nsudo chmod 0755 /usr/local/bin/cage-log-run\n" + `sudo install -d -m 0755 /etc/systemd/journald@cage.conf.d
sudo tee /etc/systemd/journald@cage.conf.d/limits.conf >/dev/null <<'CAGE_JOURNAL'
[Journal]
Storage=persistent
SystemMaxUse=10M
SystemMaxFileSize=1M
RuntimeMaxUse=10M
RuntimeMaxFileSize=1M
MaxRetentionSec=14day
MaxFileSec=1day
RateLimitIntervalSec=30s
RateLimitBurst=200
CAGE_JOURNAL
sudo systemctl try-restart systemd-journald@cage.service
`
}
