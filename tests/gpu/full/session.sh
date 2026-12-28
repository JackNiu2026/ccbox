#!/bin/bash
set -Eeuo pipefail
. ./profile
. ./mode
[[ $EUID == 0 && $PWD == /mnt/qa && -f /etc/apt/apt.conf.d/99ccboxqa ]]
if [[ $phase == noseat ]]; then systemctl stop seatd; fi
uname -r
modinfo -F filename virtio_gpu || true
ls -l /dev/dri /run/seatd.sock /sys/firmware/qemu_fw_cfg/by_name/opt/org.ccbox/display || true
diagnose() {
  echo "CCBOX_FAILED_LINE=$1"
  for unit in cage-display cage-browser cage-window-manager cage-webvnc seatd; do
    systemctl show "$unit" -p ActiveState -p SubState -p NRestarts || true
    journalctl --namespace=cage --no-pager -u "$unit" -n 14 || true
  done
  journalctl --no-pager -u seatd -n 15 || true
}
trap 'diagnose "$LINENO"' ERR
findmnt -no OPTIONS /run
if [[ $action == resume ]]; then before=$(sha256sum /etc/claude-cage/components.json); fi
cd "$workhome"
sudo -H -u "$work" bash -l <"/mnt/qa/$action"
test -s /etc/claude-cage/components.json
if [[ $action == resume ]]; then [[ $before == "$(sha256sum /etc/claude-cage/components.json)" ]]; fi
test ! -e /etc/claude-cage/components.updating
for service in cage-display cage-window-manager cage-browser cage-webvnc cage-editor.socket; do
  echo "Checking $service"
  systemctl is-active "$service"
done
curl --max-time 25 -fsS http://127.0.0.1:18080/healthz >/dev/null
echo CCBOX_EDITOR_OK
bpid=$(systemctl show cage-browser -p MainPID --value)
nsenter -m -t "$bpid" -- findmnt -T /usr/bin/xrandr -no TARGET,OPTIONS
sudo -H -u "$browser" env DISPLAY=:77 xrandr --current | head -n 3 || true
sudo -H -u "$browser" env DISPLAY=:77 glxinfo -B | grep -E 'renderer|accelerated|version string' || true
python3 -I /mnt/qa/chromium.py "$expected"
sudo -H -u "$browser" env DISPLAY=:77 python3 -I /mnt/qa/check.py "$expected" <.config/claude-cage/browser-password
echo "CCBOX_FULL_OK $action $expected"
