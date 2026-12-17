#!/bin/bash
set -euo pipefail

case "${CCBOX_MACOS_ARCH:?}" in
  arm64)
    brew install glib gettext pcre2
    ;;
  amd64)
    # build-intel-macos-runtime.sh provides pinned GLib and PCRE2. Upgrading
    # the runner's copies triggers an unrelated Homebrew toolchain rebuild.
    export HOMEBREW_NO_INSTALL_UPGRADE=1
    for formula in gettext libffi pixman pkgconf; do
      if ! brew list --versions "$formula" >/dev/null 2>&1; then
        brew install "$formula"
      fi
    done
    tools="$RUNNER_TEMP/ccbox-build-tools"
    python3 -m venv "$tools"
    "$tools/bin/python" -m pip install --only-binary=:all: --require-hashes -r /dev/stdin <<'REQ'
meson==1.9.1 --hash=sha256:f824ab770c041a202f532f69e114c971918ed2daff7ea56583d80642564598d0
ninja==1.13.0 --hash=sha256:fa2a8bfc62e31b08f83127d1613d10821775a0eb334197154c4d6067b7068ff1
REQ
    echo "$tools/bin" >> "$GITHUB_PATH"
    ;;
  *) exit 2 ;;
esac
