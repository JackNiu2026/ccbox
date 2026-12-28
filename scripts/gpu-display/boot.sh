# Only supported Windows QEMU boots supply this fw_cfg entry. Its content
# is an identifier, never code. The launcher below comes from the CCBox binary.
if [[ -x /usr/bin/seatd && ! -d /sys/firmware/qemu_fw_cfg ]]; then
  sudo -n modprobe qemu_fw_cfg 2>/dev/null || true
fi
if [[ -d /sys/firmware/qemu_fw_cfg/by_name/opt/org.ccbox/display && -S /run/seatd.sock ]]; then
sudo -n /bin/bash -se <<'CCBOX_DISPLAY_RUNTIME' || echo 'CCBox: retaining VNC display.' >&2
set -euo pipefail
id=/sys/firmware/qemu_fw_cfg/by_name/opt/org.ccbox/display/raw
[[ -r $id ]] && compgen -G '/dev/dri/renderD*' >/dev/null && compgen -G '/sys/class/drm/card*-Virtual-1' >/dev/null || exit 0
for f in X0tigervnc Xwayland sway swaymsg xrandr python3 Xtigervnc; do
  [[ -x /usr/bin/$f ]] || exit 0
done
/usr/bin/python3 -I -c 'from Xlib import display'
getent group render >/dev/null
group=$(stat -c %G /run/seatd.sock)
[[ $group =~ ^(video|seat|seatd|_seatd)$ ]] || exit 0
user=$(systemctl show cage-display.service -p User --value)
[[ $user =~ ^[a-z_][a-z0-9_-]*$ && $user != root ]] || exit 0
[[ $(systemctl show cage-browser.service -p User --value) == "$user" ]] || exit 0
home=$(getent passwd "$user" | cut -d: -f6)
[[ $home =~ ^/[a-zA-Z0-9_/-]+$ && -f $home/.vnc/passwd ]] || exit 0
size=$(sed -nE 's@^ExecStart=/usr/local/bin/cage-log-run /usr/bin/Xtigervnc :77 -geometry ([0-9]+x[0-9]+) .*@\1@p' /etc/systemd/system/cage-display.service)
[[ $size =~ ^[0-9]{3,4}x[0-9]{3,4}$ ]] || exit 0
args=":77 -geometry $size -depth 24 -rfbport 15900 -localhost -nolisten tcp -SecurityTypes VncAuth -PasswordFile $home/.vnc/passwd -AlwaysShared"
grep -Fxq "ExecStart=/usr/local/bin/cage-log-run /usr/bin/Xtigervnc $args" /etc/systemd/system/cage-display.service || exit 0
# Respect custom units and the explicit persistent maintenance path.
for unit in cage-display cage-browser; do
  [[ -z $(systemctl show "$unit.service" -p DropInPaths --value) ]] || exit 0
done
lib=/run/ccbox-display-runtime
display=/run/systemd/system/cage-display.service.d
browser=/run/systemd/system/cage-browser.service.d
install -d -m 0755 "$lib" "$display" "$browser" /run/ccbox-gpu-id
exec 9>"$lib/lock"
flock -n 9 || exit 0
[[ ! -e $browser/70-ccbox-gpu.conf && ! -e $display/70-ccbox-gpu.conf ]] || exit 0
install -m 0444 "$id" /run/ccbox-gpu-id/session
printf '%s' '@CCBOX_DISPLAY@' | base64 -d | gzip -dc > "$lib/display"
chmod 0755 "$lib/display"
cat > "$lib/browser.conf" <<UNIT
[Service]
SupplementaryGroups=render
BindReadOnlyPaths=/usr/bin:/run/ccbox-gpu-tools
BindReadOnlyPaths=$lib/display:/usr/bin/xrandr
ExecPaths=/usr/bin/xrandr
UNIT
cat > "$lib/display.conf" <<UNIT
[Service]
RuntimeDirectory=ccbox-gpu-browser
RuntimeDirectoryMode=0700
SupplementaryGroups=render $group
ExecStart=
ExecStart=/usr/local/bin/cage-log-run /usr/bin/python3 -I $lib/display $args
ExecStartPost=/usr/bin/python3 -I $lib/display --wait-ready
UNIT
# Link complete files only. Roll back this boot's overrides if reload fails.
rollback() {
  if [[ $browser/70-ccbox-gpu.conf -ef $lib/browser.conf ]]; then unlink "$browser/70-ccbox-gpu.conf"; fi
  if [[ $display/70-ccbox-gpu.conf -ef $lib/display.conf ]]; then unlink "$display/70-ccbox-gpu.conf"; fi
  systemctl daemon-reload || true
}
trap rollback ERR
ln "$lib/browser.conf" "$browser/70-ccbox-gpu.conf"
ln "$lib/display.conf" "$display/70-ccbox-gpu.conf"
systemctl daemon-reload
trap - ERR
CCBOX_DISPLAY_RUNTIME
fi
