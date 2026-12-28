#!/usr/bin/env bash
# Run on a disposable native Linux runner only.
set -euo pipefail
cd "$(dirname "$0")/../.."
arch=$(dpkg --print-architecture)
case "$arch" in amd64|arm64) ;; *) exit 2;; esac
export LIBGUESTFS_BACKEND=direct
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
mkdir -p _output/images
base=ccbox-base-debian13-$arch.qcow2
read -r url hash < <(python3 - "$arch" <<'PY'
import re,sys
text=open('third_party/lima/templates/_images/debian-13.yaml').read()
matches=re.findall(r'location: "(https://cloud\.debian\.org/images/cloud/trixie/[^"]+/debian-13-genericcloud-'+sys.argv[1]+r'-[^"]+\.qcow2)"\s+arch: "[^"]+"\s+digest: "sha512:([a-f0-9]{128})"',text)
assert len(matches)==1
print(*matches[0])
PY
)
curl --fail --location --proto '=https' --proto-redir '=https' --retry 3 -o "$dir/source" "$url"
printf '%s  %s\n' "$hash" "$dir/source" | sha512sum -c -
qemu-img create -f qcow2 "$dir/prepared" 9G
virt-resize --expand /dev/sda1 --format qcow2 --output-format qcow2 "$dir/source" "$dir/prepared"
sed -n -e '/^schema_url_resolve() {$/,/^}$/p' -e '/^code_server_schemas() {$/,/^}$/p' agent-vm.setup.sh > "$dir/schemas"
(
  source "$dir/schemas"
  declare -F code_server_schemas >/dev/null
  [[ "$(schema_url_resolve https://example.org/a/b.json ../c.json)" == https://example.org/c.json ]]
)
virt-customize --format qcow2 -a "$dir/prepared" --network \
  --upload "$dir/schemas":/tmp/ccbox-editor-schemas \
  --upload internal/cage/tool-versions.env:/tmp/versions \
  --upload scripts/gpu-display/debian-packages.txt:/tmp/ccbox-graphics-packages \
  --upload scripts/base-image/provision.sh:/tmp/prepare \
  --run-command 'bash /tmp/prepare' --delete /tmp/versions --delete /tmp/prepare --delete /tmp/ccbox-editor-schemas --delete /tmp/ccbox-graphics-packages
virt-sysprep --format qcow2 -a "$dir/prepared" \
  --operations machine-id,ssh-hostkeys,ssh-userdir,logfiles,tmp-files,bash-history,dhcp-client-state,udev-persistent-net
virt-customize --format qcow2 -a "$dir/prepared" --no-network \
  --run-command 'test ! -e /var/lib/cloud/instance && test ! -d /home/cage && test ! -d /home/cage-browser && test -z "$(find /etc/ssh -name "ssh_host_*")" && truncate -s0 /etc/machine-id'
virt-sparsify --in-place "$dir/prepared"
qemu-img convert -f qcow2 -O qcow2 -c "$dir/prepared" "$dir/$base"
qemu-img check "$dir/$base"
cp "$dir/$base" "_output/images/$base"
(cd _output/images && sha512sum "$base" | tee "$base.sha512")
