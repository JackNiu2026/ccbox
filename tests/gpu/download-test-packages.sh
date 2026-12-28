#!/bin/bash
# Temporary test media only. Run inside a disposable Debian 13 container.
set -euo pipefail
[[ -f /.dockerenv && -d /out && -f /prepare ]]
export DEBIAN_FRONTEND=noninteractive
apt-get -o Acquire::Retries=4 update
apt-get install -y --no-install-recommends ca-certificates curl xorriso apt-utils
curl --fail --location --retry 3 https://deb.nodesource.com/gpgkey/nodesource-repo.gpg.key -o /etc/apt/keyrings/nodesource.asc
echo "deb [arch=amd64 signed-by=/etc/apt/keyrings/nodesource.asc] https://deb.nodesource.com/node_24.x nodistro main" >/etc/apt/sources.list.d/nodesource.list
apt-get -o Acquire::Retries=4 -o APT::Update::Error-Mode=any update
mkdir -p /media/packages/partial
touch /tmp/empty
apt-get -o Dir::Cache::archives=/media/packages -o Dir::State::status=/tmp/empty -o Acquire::Retries=4 \
  --download-only --no-install-recommends -y install apt curl jq git zsh rsync dbus-user-session \
  pulseaudio pulseaudio-utils iptables python3 nodejs chromium chromium-l10n chromium-sandbox \
  fonts-liberation fonts-dejavu-core xvfb xauth locales tzdata tigervnc-standalone-server openbox \
  xdg-utils x11-xserver-utils tigervnc-tools novnc websockify fonts-noto-cjk fonts-noto-color-emoji \
  python3-xlib xsettingsd xdotool libgtk-3-0t64 ibus ibus-gtk3 gir1.2-ibus-1.0 gir1.2-gtk-3.0 python3-gi \
  linux-image-amd64 initramfs-tools kmod seatd sway swaybg xwayland xcompmgr x11-utils libgl1-mesa-dri \
  libegl-mesa0 libglx-mesa0 mesa-utils tigervnc-scraping-server python3-pycryptodome python3-websockets
cd /media/packages
# Avoid epoch escapes and long names on ISO9660.
n=0
for f in *.deb; do n=$((n+1)); mv "$f" "p$n.deb"; done
apt-ftparchive packages . >Packages
xorriso -as mkisofs -quiet -R -V CCBOXQA -o /out/packages.iso .
sha256sum /out/packages.iso
