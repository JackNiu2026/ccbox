#!/bin/bash
# Invoked inside the existing temporary CCBox maintenance scope. No permanent
# apt source, trust store, or upgrade of the rest of the guest is requested.
set -euo pipefail
export LC_ALL=C
. /etc/os-release
test "$ID:$VERSION_ID" = debian:13
arch=$(dpkg --print-architecture)
case "$arch" in amd64|arm64) ;; *) exit 1;; esac
case "$provider" in
  codex)
    pkg=chatgpt
    suite=stable
    repo=https://persistent.oaistatic.com/codex-app-prod/linux/deb
    key=https://persistent.oaistatic.com/codex-app-prod/linux/repository-signing-key.gpg
    ext=gpg
    # 3BFA0E4AE8B8CC16A2D9BA684A3B4A566C4660E4
    pin=e8851412e552bdda220e0c88bbb3e6e2af46d4240b40ed0230cf167e7a60499c ;;
  antigravity)
    pkg=antigravity-app
    suite=antigravity-app-debian
    repo=https://us-central1-apt.pkg.dev/projects/antigravity-auto-updater-dev
    key=https://us-central1-apt.pkg.dev/doc/repo-signing-key.gpg
    ext=asc
    # 35BAA0B33E9EB396F59CA838C0BA5CE6DC6315A3
    pin=3ecc63922b7795eb23fdc449ff9396f9114cb3cf186d6f5b53ad4cc3ebfbb11f ;;
  *) exit 1 ;;
esac
marker=/var/lib/ccbox-clients/$provider
current=-
status=$(dpkg-query -W -f='${Status}' "$pkg" 2>/dev/null) || test "$?" = 1
if [[ -n "$status" && "$status" != "deinstall ok config-files" && "$status" != "unknown ok not-installed" ]]; then
  test "$status" = 'install ok installed'
  current=$(dpkg-query -W -f='${Version}' "$pkg")
  managed=false
  for file in "$marker" "$marker.pending"; do
    if test -f "$file" && test ! -L "$file" && test "$(stat -c %u "$file")" = 0 && test "$(cat "$file")" = "$current"; then managed=true; fi
  done
  "$managed"
fi
test "$current" = "$previous"
test "$(systemctl show "ccbox-ai-$provider.service" --value -p ActiveState)" = inactive
work=$(mktemp -d)
trap 'sudo -n /usr/bin/rm -rf -- "$work"' EXIT
chmod 755 "$work"
mkdir -p "$work/lists/partial" "$work/archives/partial"
curl --proto '=https' -fsS --max-time 60 "$key" -o "$work/key.$ext"
printf '%s  %s\n' "$pin" "$work/key.$ext" | sha256sum -c - >/dev/null
printf 'deb [arch=%s signed-by=%s] %s %s main\n' "$arch" "$work/key.$ext" "$repo" "$suite" > "$work/sources.list"
printf '%s\n' 'deb [signed-by=/usr/share/keyrings/debian-archive-keyring.gpg] https://deb.debian.org/debian trixie main' \
  'deb [signed-by=/usr/share/keyrings/debian-archive-keyring.gpg] https://deb.debian.org/debian-security trixie-security main' >> "$work/sources.list"
# No dependency package may come from the vendor repository.
printf 'Package: %s\nPin: origin "%s"\nPin-Priority: 990\n\nPackage: *\nPin: origin "%s"\nPin-Priority: -1\n' "$pkg" "$origin" "$origin" > "$work/preferences"
opts=(-o "Dir::Etc::sourcelist=$work/sources.list" -o Dir::Etc::sourceparts=-
 -o "Dir::Etc::preferences=$work/preferences" -o Dir::Etc::preferencesparts=-
 -o "Dir::State::lists=$work/lists" -o "Dir::Cache::archives=$work/archives"
 -o Dir::Cache::pkgcache= -o Dir::Cache::srcpkgcache= -o Acquire::Languages=none
 -o Acquire::AllowInsecureRepositories=false -o APT::Get::AllowUnauthenticated=false
 -o Acquire::https::AllowRedirect=false -o Acquire::http::AllowRedirect=false
 -o APT::Update::Error-Mode=any -o DPkg::Lock::Timeout=10)
apt_run() {
  sudo -n env LC_ALL=C DEBIAN_FRONTEND=noninteractive APT_CONFIG="$CAGE_APT_CONFIG" apt-get "${opts[@]}" "$@"
}
apt_run update >/dev/null
meta=$(sudo -n env LC_ALL=C APT_CONFIG="$CAGE_APT_CONFIG" apt-cache "${opts[@]}" show --no-all-versions "$pkg:$arch")
field() { awk -v k="$1:" '$1==k {print $2;exit}' <<<"$meta"; }
version=$(field Version)
size=$(field Size)
installed=$(field Installed-Size)
checksum=$(field SHA256)
[[ "$(field Package)" == "$pkg" && "$(field Architecture)" == "$arch" && "$version" =~ ^[0-9][0-9A-Za-z.+:~_-]{0,95}$ ]]
[[ "$size" =~ ^[0-9]+$ && "$installed" =~ ^[0-9]+$ && "$checksum" =~ ^[0-9a-f]{64}$ ]]
can_update=false
if [ "$current" != - ]; then
  dpkg --compare-versions "$version" ge "$current"
  if dpkg --compare-versions "$version" gt "$current"; then can_update=true; fi
fi
args=(--no-install-recommends --no-remove --reinstall install "$pkg:$arch=$version")
for dep in dbus-x11 xauth x11-utils x11-xserver-utils tigervnc-standalone-server tigervnc-tools openbox gnome-keyring gcr socat libglib2.0-bin xdg-utils libsecret-1-0 git; do
  case "$(dpkg-query -W -f='${Status}' "$dep" 2>/dev/null)" in
    "install ok installed"|"hold ok installed") ;;
    *) args+=("$dep") ;;
  esac
done
simulation=$(apt_run -s "${args[@]}")
grep -q "^Inst $pkg " <<<"$simulation"
if grep -Eq '^(Remv|Purg) ' <<<"$simulation"; then exit 1; fi
if awk -v pkg="$pkg" '$1=="Inst" && $2!=pkg && $3~/^\[/ {bad=1} END{exit !bad}' <<<"$simulation"; then exit 1; fi
count=$(grep -c '^Inst ' <<<"$simulation")
machine=$(cat /etc/machine-id)
test -n "$machine"
removal=
if [ "$current" != - ]; then
  removal=$(apt_run -s remove "$pkg")
  test "$(awk '/^(Inst|Remv|Purg) / {print $1,$2}' <<<"$removal")" = "Remv $pkg"
fi
tx=$(printf '%s\n' "$machine" "$arch" "$provider" "$pin" "$current" "$version" "$checksum" "$simulation" "$removal" | sha256sum | cut -d' ' -f1)
case "$action" in
  check) printf 'PLAN %s %s %s %s %s %s\n' "$tx" "$version" "$size" "$installed" "$count" "$can_update"; exit 0 ;;
  install) test "$current" = - ;;
  update) test "$can_update" = true ;;
  repair) test "$current" = "$version" ;;
  remove) test "$current" != - ;;
  *) exit 1 ;;
esac
test "$tx" = "$expected"
test "$(systemctl show "ccbox-ai-$provider.service" --value -p ActiveState)" = inactive
authorize_commit() {
  test "$(curl -fsSI --max-time 5 --noproxy '' -o /dev/null -w '%{http_code}' http://ccbox.invalid/commit)" = 204
}
if [ "$action" = remove ]; then
  authorize_commit
  apt_run -y remove "$pkg" >/dev/null
  for file in "$marker" "$marker.pending"; do
    if test -f "$file"; then sudo -n unlink "$file"; fi
  done
else
  test "$(df -Pk /usr | awk 'NR==2 {print $4}')" -ge "$((installed+size/1024+524288))"
  sudo -n install -d -m 0755 /var/lib/ccbox-clients
  apt_run --download-only -y "${args[@]}" >/dev/null
  authorize_commit
  printf '%s\n' "$version" | sudo -n tee "$marker.pending" >/dev/null
  apt_run --no-download -y "${args[@]}" >/dev/null
  test "$(dpkg-query -W -f='${Status} ${Version}' "$pkg")" = "install ok installed $version"
  test -x "/usr/bin/$pkg"
  sudo -n mv -f "$marker.pending" "$marker"
fi
printf 'DONE\n'
