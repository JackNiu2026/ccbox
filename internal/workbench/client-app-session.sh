#!/bin/bash
set -euo pipefail
umask 077
provider=$1
profile=$2
sid=$3
[[ $sid =~ ^[a-f0-9]{24}$ && $profile =~ ^[a-f0-9]{24}$ ]]
scheme=$provider
case "$provider" in
 codex) executable=/usr/bin/chatgpt; first=90 ;;
 antigravity) executable=/usr/bin/antigravity-app; first=91 ;;
 grok) executable=/usr/share/cursor/cursor; scheme=cursor; first=92 ;;
 *) exit 1 ;;
esac
runtime=/run/ccbox-ai-$sid
test "$XDG_RUNTIME_DIR" = "$runtime"
if [ "$#" = 3 ]; then
  # Fail closed on links, aliases, and directories belonging to another user.
  test "$(realpath -e "$HOME")" = "$HOME"
  base=$HOME
  for dir in .local share ccbox ai "$provider" "$profile"; do
    base=$base/$dir
    test ! -L "$base"
    test -d "$base"
    test -O "$base"
  done
  test ! -L "$base/.ccbox-profile"
  test "$(cat "$base/.ccbox-profile")" = "$provider:$profile"
  chmod 700 "$base"
  export HOME="$base"
  cd "$HOME"
  for dir in .config .local .local/share .local/state .cache .cache/cage-input .codex .gemini browser app; do
    test ! -L "$dir"
    if [ ! -d "$dir" ]; then mkdir "$dir"; fi
    test -O "$dir"
  done
  export XDG_CONFIG_HOME="$HOME/.config" XDG_DATA_HOME="$HOME/.local/share"
  export XDG_STATE_HOME="$HOME/.local/state" XDG_CACHE_HOME="$HOME/.cache" CODEX_HOME="$HOME/.codex"
  export XAUTHORITY="$runtime/Xauthority" XDG_CURRENT_DESKTOP=Openbox
  export BROWSER="$runtime/xdg-open" PATH="$runtime:/usr/local/bin:/usr/bin:/bin"
  export CCBOX_PROVIDER="$scheme" CCBOX_EXECUTABLE="$executable" CCBOX_NOTIFY="$NOTIFY_SOCKET"
  unset NOTIFY_SOCKET
  for n in $(seq "$first" 3 119); do
    if [ ! -e "/tmp/.X$n-lock" ] && [ ! -e "/tmp/.X11-unix/X$n" ]; then
      export DISPLAY=:$n
      printf '%s\n' "$DISPLAY" > "$runtime/display"
      break
    fi
  done
  test -s "$runtime/display"
  exec dbus-run-session -- /bin/bash "$0" "$@" inner
fi
# The helper only exists for this service generation. The browser and the
# handler die with the same control group. Never hand off to a global opener.
cat > "$BROWSER" <<'OPEN'
#!/bin/bash
set -eu
test "$#" = 1
cd "$HOME"
lease="$XDG_RUNTIME_DIR/login"
token=$(cat "$lease" 2>/dev/null || :)
# Ordinary browsing has no login transaction and cannot dispatch a callback.
if [ -z "$token" ]; then
  case "$1" in
    https://help.openai.com/*|https://developers.openai.com/codex/*|https://antigravity.google.com/docs/*|https://github.com/*)
      [[ "$1" != *"?"* && "$1" != *"#"* && "$1" != *".."* && "$1" != *"%"* ]] || exit 1
      unset CCBOX_BROWSER_TRANSACTION
      exec /usr/bin/chromium --no-first-run --no-default-browser-check --disable-background-mode \
        --password-store=gnome-libsecret --user-data-dir="$XDG_RUNTIME_DIR/web" "$1" ;;
    *) exit 1 ;;
  esac
fi
[[ $token =~ ^[a-f0-9]{24}$ ]]
valid_lease() {
  test "$(cat "$lease" 2>/dev/null)" = "$token" || return 1
  local age
  age=$(( $(date +%s) - $(stat -c %Y "$lease") ))
  test "$age" -ge 0 && test "$age" -lt 10
}
valid_lease
case "$1" in
  https://*|http://localhost:*|http://127.0.0.1:*)
    export CCBOX_BROWSER_TRANSACTION="$token"
    /usr/bin/chromium --no-first-run --no-default-browser-check --disable-background-mode \
      --password-store=gnome-libsecret --user-data-dir="$XDG_RUNTIME_DIR/browser-$token" "$1" &
    browser=$!
    while kill -0 "$browser" 2>/dev/null; do
      if ! valid_lease; then kill -TERM "$browser" 2>/dev/null || :; break; fi
      sleep 1
    done
    wait "$browser" ;;
  "$CCBOX_PROVIDER"://*)
    test "${CCBOX_BROWSER_TRANSACTION:-}" = "$token"
    test -e "$XDG_RUNTIME_DIR/ready"
    kill -0 "$(cat "$XDG_RUNTIME_DIR/launcher")"
    valid_lease
    unlink "$lease"
    args=()
    if [ "$CCBOX_PROVIDER" = cursor ]; then args+=(--open-url --); fi
    exec "$CCBOX_EXECUTABLE" --user-data-dir="$HOME/app" --password-store=gnome-libsecret "${args[@]}" "$1" ;;
  *) exit 1 ;;
esac
OPEN
chmod 700 "$BROWSER"
# Keep transient protocol handlers outside persistent user data.
export XDG_DATA_DIRS="$runtime/share:/usr/local/share:/usr/share"
mkdir -p "$runtime/share/applications"
printf '%s\n' '[Desktop Entry]' 'Type=Application' 'Name=CCBox' 'NoDisplay=true' \
  "Exec=$BROWSER %u" "MimeType=x-scheme-handler/$scheme;x-scheme-handler/https;x-scheme-handler/http;" > "$runtime/share/applications/ccbox-ai.desktop"
for scheme in "$scheme" http https; do xdg-mime default ccbox-ai.desktop "x-scheme-handler/$scheme"; done
dbus-update-activation-environment XDG_DATA_DIRS
touch "$XAUTHORITY"
xauth -f "$XAUTHORITY" add "$DISPLAY" . "$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')"
od -An -N4 -tx1 /dev/urandom | tr -d ' \n' > "$runtime/password"
tigervncpasswd -f < "$runtime/password" > "$runtime/vnc-password"
Xtigervnc "$DISPLAY" -geometry 1600x1000 -depth 24 -rfbport -1 -rfbunixpath "$runtime/vnc.sock" \
 -rfbunixmode 0600 -nolisten tcp -auth "$XAUTHORITY" -SecurityTypes VncAuth -PasswordFile "$runtime/vnc-password" -AlwaysShared &
vnc=$!
for i in $(seq 1 100); do
  if xdpyinfo >/dev/null 2>&1; then break; fi
  kill -0 "$vnc"
  sleep .1
done
xdpyinfo >/dev/null
openbox &
mkfifo -m 0600 "$runtime/unlock"
gnome-keyring-daemon --unlock --components=secrets < "$runtime/unlock" >/dev/null
unlink "$runtime/unlock"
for name in login default; do
  unlocked=false
  for i in $(seq 1 50); do
    if gdbus call --session --dest org.freedesktop.secrets --object-path "/org/freedesktop/secrets/aliases/$name" \
      --method org.freedesktop.DBus.Properties.Get org.freedesktop.Secret.Collection Locked 2>/dev/null | grep -q false; then
      unlocked=true; break
    fi
    sleep .1
  done
  "$unlocked"
done
scale=2
if [[ -r /etc/claude-cage/display-scale && $(< /etc/claude-cage/display-scale) == 1.5 ]]; then scale=1.5; fi
printf '%s\n' "$scale" > "$runtime/base-display-scale"
# Keep compatibility with installed bridges whose IBus address uses HOME.
sed 's|^bus_socket="$input_root/bus"$|bus_socket="$XDG_RUNTIME_DIR/ibus"|' /usr/local/bin/cage-input-session > "$runtime/input-session"
/bin/bash "$runtime/input-session" "$executable" --user-data-dir="$HOME/app" --force-device-scale-factor="$scale" --password-store=gnome-libsecret &
launcher=$!
printf '%s\n' "$launcher" > "$runtime/launcher"
for i in $(seq 1 250); do
  kill -0 "$launcher"
  if xprop -root _NET_CLIENT_LIST 2>/dev/null | grep -q '0x[1-9a-f]'; then
    touch "$runtime/ready"
    NOTIFY_SOCKET="$CCBOX_NOTIFY" systemd-notify --ready
    wait -n "$launcher" "$vnc"
    exit
  fi
  sleep .1
done
exit 1
