# POSIX sh, shared by the root bootstrap and unprivileged setup scripts.
# Never remove a package lock or signal its owner. Keep one retry budget
# across calls in this shell, counting only time spent waiting for a lock.
ccbox_lock_spent=0
ccbox_wait_package() {
  ccbox_waited=0
  while :; do
    # The primary output carries download progress and must remain live.
    if ccbox_error=$("$@" </dev/null 2>&1 >&4); then
      [ -z "$ccbox_error" ] || printf '%s\n' "$ccbox_error" >&2
      if [ "$ccbox_waited" -gt 0 ]; then echo CAGE_APT_RESUME; fi
      return 0
    else
      ccbox_status=$?
    fi
    if { [ "$ccbox_status" -eq 100 ] || [ "$ccbox_status" -eq 2 ]; } &&
       printf '%s\n' "$ccbox_error" | awk '
         /Permission denied|Operation not permitted/ { other=1; next }
         /^E: Could not get lock .*([Hh]eld by process|Resource temporarily unavailable)/ { busy=1; next }
         /^dpkg: error: .*lock.*(locked by|[Hh]eld by|another process)/ { busy=1; next }
         /^E: (Unable to acquire the dpkg frontend lock|Unable to lock directory|Unable to lock the administration directory)/ { next }
         /^E:|^dpkg: error:/ { other=1 }
         END { exit !(busy && !other) }
       '; then
      if [ "$ccbox_lock_spent" -lt 300 ]; then
        if [ $((ccbox_waited % 5)) -eq 0 ]; then
          printf 'CAGE_APT_WAIT %s\n' "$ccbox_waited"
        fi
        sleep 1 || return $?
        ccbox_waited=$((ccbox_waited + 1))
        ccbox_lock_spent=$((ccbox_lock_spent + 1))
        continue
      fi
      printf '%s\nAPT_LOCK_WAIT seconds=%s\n' "$ccbox_error" "$ccbox_waited" >&2
    else
      if [ "$ccbox_waited" -gt 0 ]; then echo CAGE_APT_RESUME; fi
      [ -z "$ccbox_error" ] || printf '%s\n' "$ccbox_error" >&2
    fi
    return "$ccbox_status"
  done
} 4>&1

ccbox_required_package() {
  ccbox_action=$1
  shift
  ccbox_wait_package "$@" || {
    ccbox_code=$?
    printf 'APT_FAILED exit=%s command=apt-get %s\n' "$ccbox_code" "$ccbox_action" >&2
    return "$ccbox_code"
  }
}
