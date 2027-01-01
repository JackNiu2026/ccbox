#!/usr/bin/env bash
set -euo pipefail
# Keep dbus-daemon and other children from announcing readiness for the app.
if [ "${CAGE_DESKTOP_SESSION:-}" != 1 ]; then
  export CAGE_DESKTOP_SESSION=1 CAGE_NOTIFY_SOCKET="$NOTIFY_SOCKET"
  unset NOTIFY_SOCKET
  exec dbus-run-session -- "$0"
fi
runtime=/run/cage-desktop
display=:78
slot=${CCBOX_DESKTOP_SLOT:-}
profile_args=()
umask 077
if [ -n "$slot" ]; then
  case "$slot" in 2|3|4) ;; *) exit 2 ;; esac
  runtime="/run/ccbox-claude-desktop-$slot"
  display=":$((77 + slot))"
  base="$HOME/.local/share/ccbox-desktop-instances/$slot"
  test ! -L "$base" && test ! -L "$base/home" && test ! -L "$base/app"
  mkdir -p "$base/home/.local/bin" "$base/app"
  export HOME="$base/home" CCBOX_DESKTOP_DATA="$base/app"
  export XDG_CONFIG_HOME="$HOME/.config" XDG_DATA_HOME="$HOME/.local/share" XDG_CACHE_HOME="$HOME/.cache"
  export CLAUDE_CONFIG_DIR="$HOME/.claude"
  profile_args=("--user-data-dir=$CCBOX_DESKTOP_DATA")
  ln -sfn /usr/local/bin/ccbox-instance-open "$HOME/.local/bin/xdg-open"
  mkdir -p "$XDG_DATA_HOME/applications" "$XDG_CONFIG_HOME"
  printf '%s\n' '[Desktop Entry]' 'Type=Application' 'Name=CCBox Claude Desktop' 'NoDisplay=true' \
    'Exec=/usr/local/bin/ccbox-instance-open %u' 'MimeType=x-scheme-handler/claude;x-scheme-handler/https;x-scheme-handler/http;' \
    > "$XDG_DATA_HOME/applications/ccbox-desktop-instance.desktop"
  for scheme in claude http https; do
    xdg-mime default ccbox-desktop-instance.desktop "x-scheme-handler/$scheme"
  done
  cd "$HOME"
fi
export DISPLAY="$display" XAUTHORITY="$runtime/Xauthority"
export XDG_RUNTIME_DIR="$runtime" XDG_CURRENT_DESKTOP=Openbox
export PATH="$HOME/.local/bin:$PATH" BROWSER=/usr/local/bin/cage-open
if [ -n "$slot" ]; then
  export BROWSER=/usr/local/bin/ccbox-instance-open
  dbus-update-activation-environment HOME XDG_CONFIG_HOME XDG_DATA_HOME XDG_CACHE_HOME CCBOX_DESKTOP_DATA BROWSER PATH
fi
dbus-update-activation-environment DISPLAY XAUTHORITY XDG_RUNTIME_DIR XDG_CURRENT_DESKTOP
touch "$XAUTHORITY"
xauth -f "$XAUTHORITY" add "$DISPLAY" . "$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')"
printf '%s' "$DBUS_SESSION_BUS_ADDRESS" > "$XDG_RUNTIME_DIR/bus-address"
password="$HOME/.config/claude-cage/desktop-password"
if [ ! -s "$password" ]; then
  mkdir -p "$(dirname "$password")"
  od -An -N4 -tx1 /dev/urandom | tr -d ' \n' > "$password"
fi
tigervncpasswd -f < "$password" > "$XDG_RUNTIME_DIR/vnc-password"
Xtigervnc "$DISPLAY" -geometry 1600x1000 -depth 24 -rfbport -1 -rfbunixpath "$XDG_RUNTIME_DIR/vnc.sock" -rfbunixmode 0600 -nolisten tcp -auth "$XAUTHORITY" -SecurityTypes VncAuth -PasswordFile "$XDG_RUNTIME_DIR/vnc-password" -AlwaysShared &
display_pid=$!
trap 'kill "$display_pid" 2>/dev/null || true' EXIT
for i in $(seq 1 100); do
  if xdpyinfo -display "$DISPLAY" >/dev/null 2>&1; then break; fi
  kill -0 "$display_pid"
  sleep .1
done
xdpyinfo -display "$DISPLAY" >/dev/null
openbox --config-file /etc/claude-cage/desktop-openbox.xml &
# Lower the refresh rate of unattended animation. Optional on older guests.
if [ -x /usr/local/bin/cage-display-governor ]; then
  /usr/local/bin/cage-display-governor &
fi
mkfifo -m 0600 "$XDG_RUNTIME_DIR/unlock"
gnome-keyring-daemon --unlock --components=secrets < "$XDG_RUNTIME_DIR/unlock" >/dev/null || exit 71
rm "$XDG_RUNTIME_DIR/unlock"
# Do not replace or erase an existing keyring when the supplied key is wrong.
keyring_unlocked() {
  gdbus call --session --dest org.freedesktop.secrets --object-path /org/freedesktop/secrets/aliases/login --method org.freedesktop.DBus.Properties.Get org.freedesktop.Secret.Collection Locked 2>/dev/null | grep -q false &&
  gdbus call --session --dest org.freedesktop.secrets --object-path /org/freedesktop/secrets/aliases/default --method org.freedesktop.DBus.Properties.Get org.freedesktop.Secret.Collection Locked 2>/dev/null | grep -q false
}
for i in $(seq 1 50); do
  if keyring_unlocked; then break; fi
  sleep .1
done
keyring_unlocked || { echo '无法解锁已有密钥环，登录数据未修改。' >&2; exit 71; }
touch "$XDG_RUNTIME_DIR/keyring-ready"
# Record the running application's density for clients that reconnect later.
display_scale=2
if [[ -r /etc/claude-cage/display-scale && $(< /etc/claude-cage/display-scale) == 1.5 ]]; then
  display_scale=1.5
fi
printf '%s\n' "$display_scale" > "$XDG_RUNTIME_DIR/display-scale"
printf '%s\n' "$display_scale" > "$XDG_RUNTIME_DIR/base-display-scale"
scale_args=(--force-device-scale-factor="$display_scale")
if command -v xsettingsd >/dev/null; then
  dpi=$(awk -v scale="$display_scale" 'BEGIN {printf "%.0f", scale * 96 * 1024}')
  # Settings that stay as they are when a viewer changes the density.
  # Cage owns the embedded app's window controls; keep its native buttons hidden.
  printf 'Gtk/DecorationLayout ":"\n' > "$XDG_RUNTIME_DIR/xsettings.fixed"
  if [ "$display_scale" = 1.5 ]; then
    # Favoring smoothness gives up the app's animations too: while one plays,
    # the app repaints its whole message area on every frame.
    printf 'Gtk/EnableAnimations 0\n' >> "$XDG_RUNTIME_DIR/xsettings.fixed"
  fi
  { printf 'Xft/DPI %s\nGdk/WindowScalingFactor 1\nGdk/UnscaledDPI %s\n' "$dpi" "$dpi"; cat "$XDG_RUNTIME_DIR/xsettings.fixed"; } > "$XDG_RUNTIME_DIR/xsettings.conf"
  xsettingsd --config="$XDG_RUNTIME_DIR/xsettings.conf" &
  printf '%s\n' "$!" > "$XDG_RUNTIME_DIR/xsettings.pid"
  /usr/bin/python3 - <<'CAGE_DESKTOP_DPI_READY'
import time
from Xlib import display
connection = display.Display()
selection = connection.intern_atom('_XSETTINGS_S0')
for attempt in range(60):
    if connection.get_selection_owner(selection):
        break
    time.sleep(.05)
else:
    raise RuntimeError('Desktop display settings unavailable')
connection.close()
CAGE_DESKTOP_DPI_READY
  scale_args=()
fi
/usr/local/bin/cage-desktop-files &
files_pid=$!
for i in $(seq 1 100); do
  kill -0 "$files_pid" 2>/dev/null || exit 72
  if [ -S "$XDG_RUNTIME_DIR/files.sock" ]; then break; fi
  sleep .1
done
test -S "$XDG_RUNTIME_DIR/files.sock" || exit 72
export GTK_USE_PORTAL=1
# Openbox is not auto-detected as a libsecret desktop by Electron. Select the
# unlocked keyring explicitly so OAuth tokens survive application restarts.
direct=(/usr/bin/python3 -I /usr/local/bin/client_runtime.py claude-desktop)
inline=0
if [ -x /usr/bin/node ] && [ -r /usr/local/lib/desktop-inline.mjs ]; then
  inline=1
fi
# Application output may contain private URLs or account data. Only report
# fixed categories. Never pass arbitrary app text to the host or journal.
desktop_diagnostics() {
  awk '
    /ProcessSingleton|SingletonLock|profile appears to be in use/ { reason="profile busy" }
    /error while loading shared libraries|cannot open shared object file/ { reason="missing library" }
    /No usable sandbox|SUID sandbox helper/ { reason="sandbox unavailable" }
    /Permission denied|EACCES/ { reason="access denied" }
    /No space left on device|ENOSPC/ { reason="disk full" }
    reason && !reported { print "desktop launch: " reason; fflush(); reported=1 }
  ' >&2
}
launch_desktop() {
  /usr/local/bin/cage-input-session "$@" "${profile_args[@]}" "${scale_args[@]}" \
    --password-store=gnome-libsecret --xdg-portal-required-version=3 \
    > /dev/null 2> >(desktop_diagnostics) &
  app_pid=$!
}
if (( inline )); then
  launch_desktop /usr/bin/node /usr/local/lib/desktop-inline.mjs
else
  launch_desktop "${direct[@]}"
fi

# Share a single startup deadline across both launchers. Never restart a
# running app or a window the user has already seen and closed.
for i in $(seq 1 200); do
  if ! kill -0 "$app_pid" 2>/dev/null; then
    rc=0
    wait "$app_pid" || rc=$?
    printf 'desktop exited before first window: inline=%d status=%d\n' "$inline" "$rc" >&2
    if (( !inline || rc == 137 || rc == 143 || rc == 130 )); then exit 73; fi
    inline=0
    if [ -S "$XDG_RUNTIME_DIR/translation.sock" ]; then rm -f "$XDG_RUNTIME_DIR/translation.sock"; fi
    launch_desktop "${direct[@]}"
    continue
  fi
  if xprop -root _NET_CLIENT_LIST 2>/dev/null | grep -q '0x[1-9a-fA-F]'; then
    NOTIFY_SOCKET="$CAGE_NOTIFY_SOCKET" systemd-notify --ready
    wait "$app_pid"
    exit 0
  fi
  sleep .1
done
exit 74
