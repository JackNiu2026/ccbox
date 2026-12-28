#!/bin/bash
# Supplied through fw_cfg to the disposable test initramfs only.
set -euo pipefail
[[ -f /init && -f /run/display.py && ! -e /dev/vda ]]
export HOME=/root
install -d -m 1777 /tmp/.X11-unix /tmp/.ICE-unix
printf '127.0.0.1 localhost\n::1 localhost\n' > /etc/hosts
# An initramfs has no network manager. Only bring up its loopback device.
python3 -I - <<'PY'
import fcntl, socket, struct
with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as s:
    request = struct.pack("16sH22x", b"lo", 1)
    fcntl.ioctl(s, 0x8914, request)
PY
mkdir -p /run/dbus /run/ccbox-gpu-id /var/lib/dbus
dbus-uuidgen --ensure
dbus-daemon --system
install -d -m 700 -o cage-browser -g cage-browser /home/cage-browser/.vnc /run/ccbox-gpu-browser
# Disposable credential in a networkless guest, never used by the app.
runuser -u cage-browser -- bash -c 'umask 077; printf "test-rfb" | tigervncpasswd -f > "$HOME/.vnc/passwd"'
id=/sys/firmware/qemu_fw_cfg/by_name/opt/org.ccbox/display/raw
if [[ -e $id ]]; then
    cat "$id" > /run/ccbox-gpu-id/session
    ls -l /dev/dri/
    if grep -qw ccbox_no_seat /proc/cmdline; then
        echo CCBOX_NO_SEAT
    else
        SEATD_VTBOUND=0 seatd -g video &
        for _ in {1..100}; do [[ ! -S /run/seatd.sock ]] || break; sleep .05; done
    fi
fi
runuser -u cage-browser -- /usr/bin/python3 -I /run/display.py :77 -geometry 2880x1800 -depth 24 -rfbport 15900 -localhost -nolisten tcp -SecurityTypes VncAuth -PasswordFile /home/cage-browser/.vnc/passwd -AlwaysShared &
python3 -I /run/display.py --wait-ready
export DISPLAY=:77
as_browser() { runuser -u cage-browser -- "$@"; }
as_browser xrandr --query | head -n 3 || true
as_browser python3 -I /run/check.py
if [[ -e $id ]] && ! grep -qw ccbox_no_seat /proc/cmdline; then
    as_browser glxinfo -B | tee /run/renderer
    grep -Ei 'OpenGL renderer string:.*virgl' /run/renderer
    ! grep -Eiq 'OpenGL renderer string:.*(llvmpipe|softpipe|swrast|warp)' /run/renderer || exit 1
    echo CCBOX_GPU_RENDERING
    as_browser timeout 8 glxgears -info > /run/frames || [[ $? == 124 ]]
    grep 'frames in' /run/frames
else
    echo CCBOX_STANDARD_VNC
fi
