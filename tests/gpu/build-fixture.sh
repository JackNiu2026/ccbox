#!/bin/bash
# Run only in the workflow's disposable Debian container. No CCBox profile,
# network credentials, forwarded ports or writable disks in the resulting VM.
set -euo pipefail
[[ -f /.dockerenv && -d /out && -f /build-fixture.sh ]]
export DEBIAN_FRONTEND=noninteractive
apt-get -o Acquire::Retries=4 update
apt-get -o Acquire::Retries=4 install -y --no-install-recommends linux-image-amd64 kmod udev cpio pigz \
    sway swaybg seatd xwayland xcompmgr x11-xserver-utils x11-utils xauth openbox \
    dbus libgl1-mesa-dri libegl-mesa0 mesa-utils fonts-dejavu-core \
    tigervnc-scraping-server tigervnc-standalone-server tigervnc-tools python3-xlib python3-pycryptodome
useradd -m -s /bin/bash -G video,render cage-browser
cd /
kernel=$(basename "$(ls /boot/vmlinuz-* | sort -V | tail -1)")
version=${kernel#vmlinuz-}
cp "/boot/$kernel" /out/vmlinuz
dpkg-query -W > /out/packages.txt
cat > /init <<'INIT'
#!/bin/bash
set -eu
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
mount -t devtmpfs devtmpfs /dev
exec </dev/null >/dev/ttyS0 2>&1
mount -t proc proc /proc
mount -t sysfs sysfs /sys
mount -t tmpfs tmpfs /run
mkdir -p /dev/pts /dev/shm /tmp /var/tmp /run/udev
mount -t devpts devpts /dev/pts
mount -t tmpfs tmpfs /dev/shm
chmod 1777 /tmp /var/tmp
modprobe qemu_fw_cfg || true
modprobe virtio_pci
modprobe virtio_gpu || true
/usr/lib/systemd/systemd-udevd --daemon
udevadm trigger --action=add
udevadm settle --timeout=8 || true
echo CCBOX_FIXTURE_READY
fw=/sys/firmware/qemu_fw_cfg/by_name/opt/org.ccbox
cat "$fw/test/raw" > /run/test.sh
cat "$fw/launcher/raw" > /run/display.py
cat "$fw/check/raw" > /run/check.py
bash /run/test.sh && echo CCBOX_FIXTURE_OK || echo CCBOX_FIXTURE_FAILED
sync
echo o > /proc/sysrq-trigger
sleep 60
INIT
chmod +x init
# Include only the kernel modules needed by the diskless Q35 guest.
{
    find bin sbin lib lib64 init home usr etc -xdev \
       \( -path usr/lib/modules -o -path usr/share/doc -o -path usr/share/locale -o -path usr/share/man \
       -o -path etc/hosts -o -path etc/resolv.conf -o -path etc/hostname -o -path etc/machine-id \) -prune -o -print
    printf '%s\n' dev sys proc run tmp var var/lib var/log
    find usr/lib/modules -type d
    find "usr/lib/modules/$version" -maxdepth 1 -name 'modules.*'
    for module in virtio_pci virtio_gpu qemu_fw_cfg evdev; do
        modprobe --set-version "$version" --show-depends "$module" | awk '/^insmod /{print $2}' | while read -r path; do
            realpath --relative-to=/ "$path"
        done
    done
} | LC_ALL=C sort -u | cpio -o -H newc | pigz -3 > /out/initrd.gz
cd /out
sha256sum vmlinuz initrd.gz packages.txt > SHA256SUMS
