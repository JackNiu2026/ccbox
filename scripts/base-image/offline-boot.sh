#!/usr/bin/env bash
# Disposable CI runner. Never write to the pinned base or accept a user VM.
set -euo pipefail
cd "$(dirname "$0")/../.."
arch=$(dpkg --print-architecture)
disk="$PWD/_output/verified-media/ccbox-base-debian13-$arch.qcow2"
[[ -f "$disk" && ! -L "$disk" ]]
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
mkdir "$dir/seed"
CCBOX_OFFLINE_TEST_DIR="$dir/seed" go test -count=1 ./internal/cli -run '^TestOfflineGuestScripts$' -v
for script in tools services start; do
  test -s "$dir/seed/$script"
  bash -n "$dir/seed/$script"
done
cd "$dir"
cat >seed/user-data <<'YAML'
#cloud-config
users:
  - name: cage
    shell: /bin/bash
    sudo: ALL=(ALL) NOPASSWD:ALL
manage_etc_hosts: true
ssh_genkeytypes: [ed25519]
runcmd:
  - mkdir -p /mnt/check
  - mount -o ro /dev/disk/by-label/cidata /mnt/check
  - bash /mnt/check/check > /dev/console 2>&1
  - poweroff
YAML
cat >seed/check <<'GUEST'
set -euo pipefail
test -f /usr/local/share/ccbox/offline-v1
test "$(ls /sys/class/net)" = lo
test -s /etc/machine-id
test -s /etc/ssh/ssh_host_ed25519_key.pub
echo "IDENTITY $(cat /etc/machine-id) $(sha256sum /etc/ssh/ssh_host_ed25519_key.pub | cut -d' ' -f1)"
cd /home/cage
for script in tools services start; do
  echo "Executing $script without external networking"
  if ! sudo -H -u cage /bin/bash -l < /mnt/check/"$script"; then
    for unit in cage-browser cage-editor cage-display cage-webvnc; do
      systemctl show "$unit" -p ActiveState -p SubState -p NRestarts || true
      journalctl --namespace=cage -u "$unit" --no-pager -n 8 || true
    done
    exit 1
  fi
done
test -f .config/claude-cage/claude-pending
test -x .local/bin/mise
test -s /etc/claude-cage/components.json
for unit in cage-browser cage-editor.socket cage-webvnc; do systemctl is-active "$unit"; done
if systemctl is-active --quiet cage-editor.service; then echo "Unexpected idle editor"; exit 1; fi
# The first two connections should both succeed through one listener.
pids=()
for request in 1 2; do
  curl --noproxy '*' --max-time 24 -fsS http://127.0.0.1:18080/healthz >/dev/null &
  pids+=("$!")
done
for pid in "${pids[@]}"; do wait "$pid"; done
systemctl is-active cage-editor.service cage-editor-forward.service
test "$(systemctl show cage-editor.service -p NRestarts --value)" = 0
echo CCBOX_OFFLINE_SERVICES_OK
GUEST
case "$arch" in
  amd64) qemu=qemu-system-x86_64; flags=(-machine pc -cpu max);;
  arm64) qemu=qemu-system-aarch64; flags=(-machine virt -cpu max -bios /usr/share/qemu-efi-aarch64/QEMU_EFI.fd);;
  *) exit 2;;
esac
for attempt in 1 2; do
  # Hosted runners can drop the temporary /dev/kvm ACL after a guest exits.
  # Keep each guest on a fresh disk even if the second requires emulation.
  if [[ ${GITHUB_ACTIONS:-} == true && -c /dev/kvm && ! -w /dev/kvm ]]; then
    sudo -n setfacl -m "u:$(id -un):rw" /dev/kvm || echo "KVM unavailable, using software emulation"
  fi
  # A hosted ARM runner has no nested virtualization. Use QEMU's virtual
  # instruction clock there so time spent translating code on the host
  # isn't charged against Chromium's in-guest handshake. The independent
  # host timeout and all application checks are still enforced.
  accel=tcg,thread=single
  timing=(-smp 1 -icount shift=0,sleep=on -rtc clock=vm)
  flags[3]=max
  if [[ -r /dev/kvm && -w /dev/kvm ]] && ( : <>/dev/kvm ); then
    accel=kvm
    timing=(-smp 2)
    flags[3]=host
  fi
  echo "Boot $attempt ($arch, $accel)"
  echo "instance-id: offline-$attempt" >seed/meta-data
  genisoimage -quiet -o seed.iso -V cidata -J -R seed
  qemu-img create -q -f qcow2 -F qcow2 -b "$disk" "$attempt.qcow2" 18G
  timeout 3000 "$qemu" "${flags[@]}" -accel "$accel" "${timing[@]}" -m 3072 -nic none -display none -monitor none -no-reboot \
    -serial stdio -drive "file=$attempt.qcow2,if=virtio,format=qcow2" \
    -drive file=seed.iso,if=virtio,format=raw,readonly=on >"$attempt.log" 2>&1 || {
      tail -n 50 "$attempt.log"; exit 1;
    }
  grep -Fq CCBOX_OFFLINE_SERVICES_OK "$attempt.log" || {
    grep -a -E 'Executing |ready|ActiveState|SubState|NRestarts|[Ee]rror|[Ff]ailed|[Mm]issing|not found' "$attempt.log" | tail -n 40 || true
    tail -n 12 "$attempt.log"
    exit 1
  }
  grep -F CCBOX_OFFLINE_SERVICES_OK "$attempt.log"
done
for field in 2 3; do
  a=$(awk -v n="$field" '/^IDENTITY /{sub(/\r$/, ""); print $n}' 1.log)
  b=$(awk -v n="$field" '/^IDENTITY /{sub(/\r$/, ""); print $n}' 2.log)
  [[ -n "$a" && -n "$b" && "$a" != "$b" ]]
done
echo "Independent offline boots passed ($arch)"
