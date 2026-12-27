#!/bin/sh
# Run as root before any dependency transaction. Keep the bootstrap independent
# of python3/curl and of archive mirrors that may have triggered APT's retry bug.
set -eu
. /etc/os-release
if [ "$ID" != debian ] || [ "${VERSION_ID:-}" != 13 ]; then
  exit 0
fi
# A package transaction cut off by a stopped environment or a power loss leaves
# dpkg's journal behind, and every later apt-get refuses to run until it is
# replayed. Replaying it only finishes the packages that were already chosen.
if [ -n "$(ls -A /var/lib/dpkg/updates 2>/dev/null)" ]; then
  printf 'Finishing an interrupted package installation...\n'
  ccbox_wait_package env -u APT_CONFIG LC_ALL=C DEBIAN_FRONTEND=noninteractive dpkg --configure -a </dev/null || {
    code=$?
    printf 'APT_FAILED exit=%s command=dpkg --configure -a\n' "$code" >&2
    exit "$code"
  }
fi
version=$(dpkg-query -W -f='${Version}' apt)
if dpkg --compare-versions "$version" ge 3.0.4; then
  exit 0
fi
printf 'Updating Debian APT %s to a version with the delayed-item memory fix...\n' "$version"
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
chmod 0755 "$stage"
mkdir -m 0755 "$stage/lists"
# Prefer HTTPS when the image has certificates. APT verifies Debian's signed
# metadata and package hashes on both transports.
schemes=http
if [ -s /etc/ssl/certs/ca-certificates.crt ]; then
  schemes='https http'
fi
apt_bootstrap_run() {
  ccbox_wait_package env LC_ALL=C DEBIAN_FRONTEND=noninteractive apt-get -o Acquire::Languages=none \
    -o Acquire::Retries=0 -o Acquire::http::Timeout=15 -o Acquire::https::Timeout=15 \
    -o DPkg::Lock::Timeout=0 -o APT::Update::Error-Mode=any \
    -o Dir::Etc::sourcelist="$stage/security.list" -o Dir::Etc::sourceparts=- \
    -o Dir::State::lists="$stage/lists" "$@" </dev/null
}
apt_bootstrap_get() {
  # Keep APT's delayed retries disabled until it has upgraded itself. A fresh
  # process can resume the same archives if every failure was a dropped transfer.
  for attempt in 1 2 3; do
    # Retain the lock budget across retries and scheme changes.
    (umask 077; : > "$stage/apt.err") || return 1
    if apt_bootstrap_run "$@" 2>"$stage/apt.err"; then
      status=0
    else
      status=$?
    fi
    errors=$(cat "$stage/apt.err") || return 1
    if [ -n "$errors" ]; then printf '%s\n' "$errors" >&2; fi
    if [ "$status" = 0 ]; then return 0; fi
    [ "$status" = 100 ] && [ "$attempt" -lt 3 ] || break
    printf '%s\n' "$errors" | awk '
      /^E: Failed to fetch / {
        sub(/^E: Failed to fetch [^ ]+ +/, "")
        if (/^(Connection timed out|unexpected eof while reading)( |$)/ ||
            /^(OpenSSL error|SSL connection failed): .*unexpected eof while reading/) {
          dropped=1
          next
        }
        other=1
      }
      /^E: Unable to fetch some archives/ { incomplete=1; next }
      /^E:/ { other=1 }
      END { exit !(dropped && incomplete && !other) }
    ' || break
    printf 'APT_RETRY interrupted download\n' >&2
  done
  return "$status"
}
status=1
for scheme in $schemes; do
  printf 'deb [signed-by=/usr/share/keyrings/debian-archive-keyring.gpg] %s://deb.debian.org/debian-security trixie-security main\n' "$scheme" > "$stage/security.list"
  if apt_bootstrap_get update; then
    status=0
    break
  else
    status=$?
    [ "$ccbox_lock_spent" -lt 300 ] || break
  fi
done
if [ "$status" != 0 ]; then
  printf 'APT_FAILED exit=%s command=apt-get update\n' "$status" >&2
  exit "$status"
fi
packages='apt libapt-pkg7.0'
if [ "$(dpkg-query -W -f='${Status}' apt-utils 2>/dev/null || true)" = 'install ok installed' ]; then
  packages="$packages apt-utils"
fi
# The package names above are fixed, and --only-upgrade preserves optional tools.
if apt_bootstrap_get install -y --only-upgrade --no-install-recommends $packages; then
  :
else
  status=$?
  printf 'APT_FAILED exit=%s command=apt-get install --only-upgrade %s\n' "$status" "$packages" >&2
  exit "$status"
fi
version=$(dpkg-query -W -f='${Version}' apt)
if ! dpkg --compare-versions "$version" ge 3.0.4; then
  printf 'APT is still %s; dependency installation stopped. Check the Debian security source and retry.\n' "$version" >&2
  exit 1
fi
printf 'Debian APT %s is ready.\n' "$version"
