#!/usr/bin/env bash
# Run on macOS. Package the original .app directly, or recover one from a legacy DMG.
set -euo pipefail
cd "$(dirname "$0")/.."
[[ $(uname -s) == Darwin ]]
directory=${1:?Expected --app or the legacy release artifact directory}
arch=${2:?Expected arm64 or amd64}
case "$arch" in
  arm64) machine=arm64; chip=AppleSilicon ;;
  amd64) machine=x86_64; chip=Intel ;;
  *) exit 2 ;;
esac
version=$(tr -d '\r\n' < VERSION)
base="CCBox-$version-macos-$arch"
image="$directory/$base.dmg"
out="$PWD/_output/macos-signing/CCBox-$version-macOS-$chip-MacSign.zip"
mkdir -p "$(dirname "$out")"
[[ ! -e "$out" && ! -L "$out" ]] || { echo "Refusing to overwrite $out" >&2; exit 1; }
work=$(mktemp -d)
mount="$work/mount"
cleanup() {
  if [[ -d "$mount" ]]; then
    hdiutil detach "$mount" >/dev/null 2>&1 || return
  fi
  rm -rf "$work"
}
trap cleanup EXIT
input=''
if [[ "$directory" == --app ]]; then
  # ditto --keepParent uses the on-disk spelling even on case-insensitive APFS.
  # Preserve the shipped folder spelling without renaming the source bundle.
  input="${CAGE_BUILD_OUTPUT:-$PWD/_output/CCBox.app}"
  [[ -d "$input" && ! -L "$input" ]]
  app="$work/ccBox.app"
  ditto "$input" "$app"
else
  (cd "$directory" && shasum -a 256 --check SHA256SUMS)
  grep -E '^[[:xdigit:]]{64}  ' "$directory/SHA256SUMS" | cut -c 67- | grep -Fx "$base.dmg"
  mkdir "$mount"
  hdiutil verify "$image"
  hdiutil attach -readonly -nobrowse -mountpoint "$mount" "$image" >/dev/null
  app="$mount/ccBox.app"
fi
[[ -d "$app" && ! -L "$app" ]]
[[ $(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$app/Contents/Info.plist") == org.ccbox.desktop ]]
[[ $(/usr/libexec/PlistBuddy -c 'Print :CageVersion' "$app/Contents/Info.plist") == "$version" ]]
[[ $(lipo -archs "$app/Contents/MacOS/Cage") == "$machine" ]]
codesign --verify --deep --strict "$app"
ditto -c -k --keepParent "$app" "$work/input.zip"
python3 - "$work/input.zip" "$arch" <<'PY'
import hashlib, json, os, sys, zipfile
path = sys.argv[1]
with zipfile.ZipFile(path) as z:
    roots = {p.split('/')[0] for p in z.namelist()}
    print(path, len(z.infolist()), 'entries,', os.path.getsize(path), 'bytes', roots)
    if any(part.lower().endswith('.kext') for name in z.namelist() for part in name.split('/')):
        raise SystemExit('Unexpected loose kernel extension in the host signing bundle')
    if sys.argv[2] == 'amd64':
        from scripts.intel_sources import verify_sources
        prefix = 'ccBox.app/Contents/Resources/intel-macos/'
        provenance = json.loads(z.read(prefix + 'provenance.json'))
        verify_sources(z, prefix, provenance['sources'])
        digest = provenance['guest_efi_sha256']
        if hashlib.sha256(z.read(prefix + 'guest-efi.img.gz')).hexdigest() != digest:
            raise SystemExit('Intel guest boot template checksum mismatch')
    mode = os.getenv("CCBOX_PACKAGE_MODE")
    limit = 2_147_483_647 if mode in ("full", "lite") else 1_000_000_000
    media = [p for p in z.namelist() if p.startswith("ccBox.app/Contents/Resources/base-images/") and not p.endswith("/")]
    if (mode in ("full", "lite") and len(media) != 1) or (mode == "update" and media):
        raise SystemExit("Signing archive media differs from requested package mode")
    if (os.path.getsize(path) > limit or len(z.infolist()) > 30_000
        or roots - {'ccBox.app', '__MACOSX'} or 'ccBox.app' not in roots):
        raise SystemExit('Unexpected signing archive structure or size')
PY
ditto -x -k "$work/input.zip" "$work/check"
copy="$work/check/ccBox.app"
codesign --verify --deep --strict "$copy"
if [[ -n "${CCBOX_PACKAGE_MODE:-}" ]]; then
  node scripts/verify-package-media.mjs "$work/check" ccBox.app/Contents/Resources "$arch"
  "$copy/Contents/Resources/cage" verify-vm-assets
fi
python3 - "${input:-$app}" "$copy" <<'PY'
from pathlib import Path
import hashlib, os, stat, sys
def tree(root):
    for p in root.rglob('*'):
        if p.is_symlink():
            yield p.relative_to(root), ('symlink', os.readlink(p))
        elif p.is_file():
            h = hashlib.sha256()
            with p.open('rb') as f:
                for chunk in iter(lambda: f.read(1048576), b''):
                    h.update(chunk)
            yield p.relative_to(root), (stat.S_IMODE(p.stat().st_mode) & 0o111, h.digest())
if dict(tree(Path(sys.argv[1]))) != dict(tree(Path(sys.argv[2]))):
    raise SystemExit('App changed during ZIP round trip')
PY
mv "$work/input.zip" "$out"
printf 'Verified single-app ZIP: %s\n' "$out"
