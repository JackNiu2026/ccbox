# Only the disposable, newly provisioned Windows Debian template reaches here.
# CCBox already shuts it down before the first user VM boots.
ccbox_prepare_graphics() {
  [[ ! -e /usr/local/share/ccbox/offline-v1 && ! -e /etc/claude-cage/components.json &&
     ! -e /etc/claude-cage/components.updating && $(uname -m) == x86_64 ]] || return 0
  ( . /etc/os-release; [[ $ID == debian && ${VERSION_ID:-} == 13 ]] ) || return 0
  if [[ ! -d /sys/firmware/qemu_fw_cfg ]]; then
    sudo -n modprobe qemu_fw_cfg || return 0
  fi
  [[ -e /sys/firmware/qemu_fw_cfg/by_name/opt/org.ccbox/display/raw ]] || return 0
  # The stock genericcloud kernel excludes virtio_gpu. Keep the cloud kernel
  # as a rescue entry and let Debian generate the initrd and boot menu.
  local packages=(@CCBOX_GPU_PACKAGES@)
  if ! modinfo virtio_gpu >/dev/null 2>&1; then
    packages+=(linux-image-amd64)
  fi
  ccbox_wait_package sudo env LC_ALL=C DEBIAN_FRONTEND=noninteractive APT_CONFIG="${CAGE_APT_CONFIG:-/dev/null}" \
    apt-get -y --no-install-recommends --no-remove install "${packages[@]}" || {
      local status=$?
      if (( status >= 128 )); then return "$status"; fi
      echo 'CCBox: optional graphics packages unavailable, retaining VNC.' >&2
    }
}
ccbox_prepare_graphics
