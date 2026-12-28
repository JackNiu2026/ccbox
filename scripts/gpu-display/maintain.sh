#!/bin/bash
# Explicit, guest-only integration for a prepared Debian CCBox environment.
# No dependency installation, user modification, bootloader edit or live restart.
set -euo pipefail
cd -- "$(dirname -- "$0")"
[[ $EUID == 0 && -f /etc/claude-cage/components.json && ! -e /etc/claude-cage/components.updating ]] || exit 2
display=/etc/systemd/system/cage-display.service.d
browser=/etc/systemd/system/cage-browser.service.d
lib=/usr/local/lib/ccbox-gpu
idunit=/etc/systemd/system/ccbox-gpu-id.service
case "${1:-}" in
  disable)
    for f in "$display/70-ccbox-gpu.conf" "$browser/70-ccbox-gpu.conf" "$idunit"; do
      if [[ -f $f && ! -L $f ]] && grep -qx '# CCBox optional GPU' "$f"; then rm -- "$f"; fi
    done
    systemctl daemon-reload
    exit 0 ;;
  enable) ;;
  *) exit 2 ;;
esac
[[ $(uname -m) == x86_64 ]]
getent group render >/dev/null
[[ ! -L $lib && ! -L $browser && ! -L $display ]]
if [[ -e $lib/display || -L $lib/display ]]; then
  [[ -f $lib/display && ! -L $lib/display ]] && grep -Fq 'One local CCBox browser screen' "$lib/display" || exit 1
fi
for f in Xtigervnc X0tigervnc Xwayland sway swaymsg xrandr python3; do
  test -x "/usr/bin/$f" || { echo "Missing $f. VNC unchanged." >&2; exit 1; }
done
/usr/bin/python3 -I -c 'from Xlib import display'
for f in "$display/70-ccbox-gpu.conf" "$browser/70-ccbox-gpu.conf" "$idunit"; do
  [[ ! -e $f && ! -L $f ]] || { echo "Already configured: $f" >&2; exit 1; }
done
[[ -S /run/seatd.sock ]] || { echo "seatd not ready" >&2; exit 1; }
seat_group=$(stat -c %G /run/seatd.sock)
[[ $seat_group =~ ^(video|seat|seatd|_seatd)$ ]] || { echo "Unsupported seat permissions" >&2; exit 1; }
user=$(systemctl show cage-display.service --property=User --value)
[[ $user =~ ^[a-z_][a-z0-9_-]*$ && $user != root ]]
[[ $(systemctl show cage-browser.service --property=User --value) == "$user" ]]
home=$(getent passwd "$user" | cut -d: -f6)
[[ $home =~ ^/[a-zA-Z0-9_/-]+$ && -f $home/.vnc/passwd ]]
original="/usr/local/bin/cage-log-run /usr/bin/Xtigervnc :77 -geometry 2880x1800 -depth 24 -rfbport 15900 -localhost -nolisten tcp -SecurityTypes VncAuth -PasswordFile $home/.vnc/passwd -AlwaysShared"
grep -Fxq "ExecStart=$original" /etc/systemd/system/cage-display.service
[[ -z $(systemctl show cage-display.service --property=DropInPaths --value) ]] || {
  echo "Custom display overrides detected. VNC unchanged." >&2
  exit 1
}
install -d -m 0755 "$display" "$browser" "$lib"
install -m 0755 display.py "$lib/display"
cat >"$idunit" <<'UNIT'
# CCBox optional GPU
[Unit]
Description=CCBox display session
ConditionPathExists=/sys/firmware/qemu_fw_cfg/by_name/opt/org.ccbox/display/raw
[Service]
Type=oneshot
RemainAfterExit=yes
RuntimeDirectory=ccbox-gpu-id
ExecStart=/usr/bin/install -m 0444 /sys/firmware/qemu_fw_cfg/by_name/opt/org.ccbox/display/raw /run/ccbox-gpu-id/session
UNIT
cat >"$browser/70-ccbox-gpu.conf" <<'UNIT'
# CCBox optional GPU
[Service]
SupplementaryGroups=render
BindReadOnlyPaths=/usr/bin:/run/ccbox-gpu-tools
BindReadOnlyPaths=/usr/local/lib/ccbox-gpu/display:/usr/bin/xrandr
UNIT
cat >"$display/70-ccbox-gpu.conf" <<UNIT
# CCBox optional GPU
[Unit]
Wants=ccbox-gpu-id.service seatd.service
After=ccbox-gpu-id.service seatd.service
[Service]
RuntimeDirectory=ccbox-gpu-browser
RuntimeDirectoryMode=0700
SupplementaryGroups=render $seat_group
ExecStart=
ExecStart=/usr/local/bin/cage-log-run $lib/display :77 -geometry 2880x1800 -depth 24 -rfbport 15900 -localhost -nolisten tcp -SecurityTypes VncAuth -PasswordFile $home/.vnc/passwd -AlwaysShared
ExecStartPost=$lib/display --wait-ready
UNIT
systemctl daemon-reload
echo 'CCBox GPU support staged for the next ordinary start.'
