#!/bin/bash
set -e
install -d /var/lib/cloud/scripts/per-boot
cat >/var/lib/cloud/scripts/per-boot/qa <<'EOF'
#!/bin/bash
exec >/dev/ttyS1 2>&1
set -e
trap 'echo "CCBOX_EXIT=$?"; sync; systemctl poweroff --no-block' EXIT
mkdir -p /mnt/qa
mount -o ro /dev/disk/by-label/cidata /mnt/qa
cd /mnt/qa
bash test.sh
EOF
chmod +x /var/lib/cloud/scripts/per-boot/qa
exec /var/lib/cloud/scripts/per-boot/qa
