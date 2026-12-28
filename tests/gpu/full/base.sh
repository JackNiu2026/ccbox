#!/bin/bash
set -Eeuo pipefail
[[ $EUID == 0 && $PWD == /mnt/qa && -b /dev/disk/by-label/CCBOXQA && ! -e /etc/claude-cage ]]
trap 'echo "Stage failed at $LINENO"' ERR
. ./profile
export DEBIAN_FRONTEND=noninteractive
uname -r
mkdir -p /mnt/pkg
mount -o ro /dev/disk/by-label/CCBOXQA /mnt/pkg
echo 'deb [trusted=yes] file:/mnt/pkg ./' >/run/ccbox-qa.list
cat >/etc/apt/apt.conf.d/99ccboxqa <<'END'
Dir::Etc::sourcelist "/run/ccbox-qa.list";
Dir::Etc::sourceparts "-";
Acquire::Languages "none";
END
apt-get update
apt-get --no-install-recommends -y install apt curl jq git zsh rsync dbus-user-session pulseaudio pulseaudio-utils iptables python3 nodejs chromium chromium-l10n chromium-sandbox fonts-liberation fonts-dejavu-core xauth xdotool libgtk-3-0t64 ibus ibus-gtk3 gir1.2-ibus-1.0 gir1.2-gtk-3.0 python3-gi mesa-utils python3-pycryptodome python3-websockets /mnt/qa/editor.deb
node --version
chromium --version
useradd --create-home --home-dir "$workhome" --shell /bin/bash "$work"
echo "$work ALL=(ALL) NOPASSWD:ALL" >/etc/sudoers.d/qa
chmod 440 /etc/sudoers.d/qa
cd "$workhome"
sudo -H -u "$work" bash -l </mnt/qa/setup
echo CCBOX_SETUP_OK
ls /boot
grep -E 'GRUB_TOP_LEVEL|version_find_latest|GRUB_FLAVOUR' /etc/grub.d/10_linux || true
grep -E '^\s+linux\s+' /boot/grub/grub.cfg | head -n 4
systemctl is-enabled seatd
dpkg-query -W linux-image-amd64 sway seatd xwayland tigervnc-scraping-server libgl1-mesa-dri
echo CCBOX_BASE_READY
