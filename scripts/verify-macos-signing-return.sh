#!/usr/bin/env bash
# Called after Gatekeeper, stapler, bundle/version/architecture and package hashes pass.
set -euo pipefail
inputs="${1:?trusted signing inputs}"
label="${2:?architecture}"
version="${3:?version}"
bundle="${4:?verified signed app}"
source_archive="${5:?verified source}"
[[ "$label" == Intel || "$label" == AppleSilicon ]]
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
[[ "${CCBOX_EXPECTED_TEAM:-}" =~ ^[A-Z0-9]{10}$ ]]
file="CCBox-$version-macOS-$label-MacSign.zip"
# Input SHA256SUMS must come from the verified build, never the return service.
[[ -f "$inputs/$file" && ! -L "$inputs/$file" ]]
(
  cd "$inputs"
  awk -v n="$file" '$2==n || $2=="./"n { count++; print } END {if (count!=1) exit 1}' SHA256SUMS |
    shasum -a 256 --check
)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
ditto -x -k "$inputs/$file" "$work/input"
original="$work/input/ccBox.app"
[[ -d "$original" && ! -L "$original" ]]
codesign --verify --deep --strict "$original"
[[ "$(/usr/libexec/PlistBuddy -c 'Print :CageVersion' "$original/Contents/Info.plist")" == "$version" ]]
rel=Contents/Resources/guest-os/project/cage-sshfs
node "$(dirname "$0")/guest-os/collect-macos-sshfs-sources.mjs" verify "$source_archive" "$original/$rel" "$version"
# Fail closed for removed/added binaries, resource changes, or an unexpected signer.
python3 - "$original" "$bundle" "$work" "$CCBOX_EXPECTED_TEAM" <<'PY'
import hashlib,os,pathlib,plistlib,re,shutil,subprocess,sys
old,new,tmp=map(pathlib.Path,sys.argv[1:4])
def tree(root):
    return {p.relative_to(root):p for p in root.rglob('*')
            if '_CodeSignature' not in p.parts and (p.is_symlink() or not p.is_dir())}
def digest(p):
    with p.open('rb') as f:
        h=hashlib.sha256()
        for block in iter(lambda:f.read(1024*1024),b''): h.update(block)
        return h.digest()
a,b=tree(old),tree(new)
if a.keys()!=b.keys(): raise SystemExit('Signing return file list changed')
def verify(p):
    subprocess.run(['codesign','--verify','--strict','-R=anchor apple generic and certificate leaf[field.1.2.840.113635.100.6.1.13] exists and certificate leaf[subject.OU] = "'+sys.argv[4]+'"',str(p)],check=True)
    details=subprocess.check_output(['codesign','-dv','--verbose=4',str(p)],stderr=subprocess.STDOUT,text=True)
    if not re.search(r'^Timestamp=.+',details,re.M) or not re.search(r'flags=0x[0-9a-f]+\([^)]*\bruntime\b',details):
        raise SystemExit(f'Missing secure timestamp or hardened runtime: {p}')
def permissions(p):
    data=subprocess.check_output(['codesign','-d','--entitlements',':-',str(p)],stderr=subprocess.DEVNULL)
    return plistlib.loads(data) if data else {}
verify(new)
for rel,x in a.items():
    y=b[rel]
    if x.is_symlink() or y.is_symlink():
        if not (x.is_symlink() and y.is_symlink() and os.readlink(x)==os.readlink(y)): raise SystemExit(f'Changed link: {rel}')
        continue
    if not x.is_file() or not y.is_file(): raise SystemExit('Unexpected file type')
    if (x.stat().st_mode ^ y.stat().st_mode) & 0o111: raise SystemExit(f'Executable flag changed: {rel}')
    if digest(x)==digest(y):
        if 'Mach-O' in subprocess.check_output(['/usr/bin/file','-b',str(x)],text=True):
            verify(y)
        continue
    for p in (x,y):
        if 'Mach-O' not in subprocess.check_output(['/usr/bin/file','-b',str(p)],text=True):
            raise SystemExit(f'Unexpected resource change: {rel}')
    verify(y)
    if permissions(x)!=permissions(y): raise SystemExit(f'Entitlements changed: {rel}')
    for src,name in [(x,'before'),(y,'after')]:
        dst=tmp/name
        shutil.copyfile(src,dst)
        subprocess.run(['codesign','--remove-signature',str(dst)],check=True)
    if digest(tmp/'before')!=digest(tmp/'after'): raise SystemExit(f'Executable changed: {rel}')
PY
