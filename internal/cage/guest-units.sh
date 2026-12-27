# BEGIN CCBox unit helpers
# Only used by setup and explicit maintenance. A missing marker (including
# after a reboot or interrupted replacement) forces a fresh systemd scan.
ccbox_units=()
ccbox_synced=/run/ccbox-units-synced
ccbox_unit() {
  local name=$1 path="/etc/systemd/system/$1" content
  content=$(cat) || return 1
  ccbox_units+=("$name")
  if [ -f "$path" ] && printf '%s\n' "$content" | cmp -s - "$path"; then
    return 0
  fi
  sudo rm -f "$ccbox_synced" || return 1
  printf '%s\n' "$content" | sudo tee "$path" >/dev/null || return 1
  sudo chmod 0644 "$path"
}
ccbox_reload_units() {
  local observed expected
  if [ -f "$ccbox_synced" ] &&
      observed=$(systemctl show --property=NeedDaemonReload --value "${ccbox_units[@]}" 2>/dev/null); then
    # systemctl separates adjacent unit records with a blank line.
    observed=${observed//$'\n\n'/$'\n'}
    expected=$(printf 'no\n%.0s' "${ccbox_units[@]}")
    if [ "$observed" = "$expected" ]; then return 0; fi
  fi
  sudo rm -f "$ccbox_synced" || return 1
  sudo systemctl daemon-reload || return $?
  sudo touch "$ccbox_synced"
}
# END CCBox unit helpers
