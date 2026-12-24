package litemedia

import _ "embed"

//go:embed seed.py
var seed string

const Receive = `set -eu
test ! -e /usr/local/share/ccbox/offline-v1
sudo install -d -o root -g root -m 0755 /var/cache/ccbox-lite
sudo tar -xf - --no-same-owner -C /var/cache/ccbox-lite`

// Must run after apt-get update and before the first package transaction.
// An absent python3-apt, stale metadata or a bad download is a cache miss.
func GuestHook() string {
	return `
cage_seed_lite_packages() {
  sudo /usr/bin/python3 -I - <<'CCBOX_LITE_APT' || echo "Using configured APT sources."
` + seed + `
CCBOX_LITE_APT
  if [[ -f /var/cache/ccbox-lite/mise.tgz && ! -e "$HOME/.local/bin/mise" ]]; then
    cage_seed_lite_mise || echo "Using the regular mise installer."
  fi
}
cage_seed_lite_mise() (
  local archive=/var/cache/ccbox-lite/mise.tgz pin stage
  case "$(dpkg --print-architecture)" in
    amd64) pin="$CAGE_MISE_NPM_AMD64_SHA256" ;;
    arm64) pin="$CAGE_MISE_NPM_ARM64_SHA256" ;;
    *) return 1 ;;
  esac
  printf '%s  %s\n' "$pin" "$archive" | sha256sum --check --status || return 1
  mkdir -p "$HOME/.local/bin" || return 1
  stage="$(mktemp "$HOME/.local/bin/.mise-new-XXXXXX")" || return 1
  trap 'rm -f -- "$stage"' EXIT
  tar -xOzf "$archive" package/bin/mise >"$stage" && chmod 0755 "$stage" && mv -n "$stage" "$HOME/.local/bin/mise"
)
`
}
