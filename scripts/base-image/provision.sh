#!/usr/bin/env bash
set -euo pipefail
# Only execute inside the uninitialized guest staged by build.sh.
[[ "$0" == /tmp/prepare && -f /tmp/versions && -f /etc/cloud/cloud.cfg && ! -e /var/lib/cloud/instance && ! -e /home/cage ]] || exit 1
export DEBIAN_FRONTEND=noninteractive
source /tmp/versions
arch=$(dpkg --print-architecture)
case "$arch" in
  amd64) gh=$CAGE_GH_AMD64_SHA256; editor=$CAGE_CODE_SERVER_AMD64_SHA256; mise=$CAGE_MISE_AMD64_SHA256; cpu=x64 ;;
  arm64) gh=$CAGE_GH_ARM64_SHA256; editor=$CAGE_CODE_SERVER_ARM64_SHA256; mise=$CAGE_MISE_ARM64_SHA256; cpu=arm64 ;;
  *) exit 2 ;;
esac
apt-get -o APT::Update::Error-Mode=any update
apt-get -y --no-install-recommends install apt ca-certificates curl git jq zsh wget build-essential pkgconf patch \
 pulseaudio pulseaudio-utils rsync iptables dbus-user-session uidmap fuse3 \
 ripgrep fd-find htop unzip zip sshfs libssl-dev libreadline-dev zlib1g-dev libyaml-dev libffi-dev \
 python3 python3-pip python3-venv python3-dev chromium chromium-l10n fonts-liberation fonts-dejavu-core \
 xvfb xauth locales tzdata tigervnc-standalone-server openbox xdg-utils x11-xserver-utils tigervnc-tools \
 novnc websockify fonts-noto-cjk fonts-noto-color-emoji python3-xlib xsettingsd xdotool libgtk-3-0t64 ibus ibus-gtk3 gir1.2-ibus-1.0 gir1.2-gtk-3.0 python3-gi
# No repository access is allowed when the packaged image starts. Include
# the virtio GPU driver and display stack at image build time instead.
if [[ $arch == amd64 ]]; then
  read -ra graphics </tmp/ccbox-graphics-packages
  apt-get -y --no-install-recommends --no-remove install linux-image-amd64 "${graphics[@]}"
  test -n "$(find /lib/modules -name 'virtio-gpu.ko*' -print -quit)"
fi
fetch(){
 curl --fail --location --proto '=https' --proto-redir '=https' --retry 3 "$1" -o "$2"
 if [ -n "$3" ]; then printf '%s  %s\n' "$3" "$2" | sha256sum -c -; fi
}
fetch https://deb.nodesource.com/gpgkey/nodesource-repo.gpg.key /etc/apt/keyrings/nodesource.asc ''
echo "deb [arch=$arch signed-by=/etc/apt/keyrings/nodesource.asc] https://deb.nodesource.com/node_24.x nodistro main" >/etc/apt/sources.list.d/nodesource.list
apt-get -o APT::Update::Error-Mode=any update
fetch "https://github.com/cli/cli/releases/download/v$CAGE_GH_VERSION/gh_${CAGE_GH_VERSION}_linux_${arch}.deb" /tmp/gh.deb "$gh"
fetch "https://github.com/coder/code-server/releases/download/v$CAGE_CODE_SERVER_VERSION/code-server_${CAGE_CODE_SERVER_VERSION}_${arch}.deb" /tmp/editor.deb "$editor"
fetch "https://github.com/jdx/mise/releases/download/v$CAGE_MISE_VERSION/mise-v$CAGE_MISE_VERSION-linux-$cpu.tar.gz" /tmp/mise.tgz "$mise"
apt-get -y --no-install-recommends install nodejs /tmp/gh.deb /tmp/editor.deb
test "$(node -p 'process.versions.node.split(".")[0]')" = 24
command -v npm
command -v code-server
command -v gh
mkdir -p /usr/local/share/ccbox
install -m 644 /tmp/mise.tgz "/usr/local/share/ccbox/$mise.tar.gz"
# Resolve the editor's optional JSON schemas once, never at first boot.
source /tmp/ccbox-editor-schemas
code_server_schemas /usr/lib/code-server/lib/vscode/extensions /usr/local/share/ccbox/editor.json
jq -e '."json.schemas" | type == "array"' /usr/local/share/ccbox/editor.json >/dev/null
dpkg --compare-versions "$(dpkg-query -W -f='${Version}' apt)" ge 3.0.4
for app in chromium pulseaudio parec rsync sshfs Xtigervnc websockify ibus-daemon openbox xrandr xdotool; do
  command -v "$app"
done
test -x /usr/sbin/iptables
python3 -c 'import gi; gi.require_version("IBus", "1.0"); gi.require_version("Gtk", "3.0")'
dpkg-query -W > /usr/local/share/ccbox/preinstalled-packages
printf '%s\n' "$arch" > /usr/local/share/ccbox/offline-v1
apt-get clean
rm -f /tmp/gh.deb /tmp/editor.deb /tmp/mise.tgz
rm -rf /var/lib/apt/lists/*
