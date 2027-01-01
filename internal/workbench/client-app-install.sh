#!/bin/bash
set -euo pipefail
# Keep both the credential and the program off argv. Stage only root-owned
# files for APT and its under-lock pre-install hook.
{
  printf '%s\n' "$CAGE_INSTALL_PROXY"
  cat <<'CCBOX_PY'
# CCBOX_INSTALL_PROGRAM
CCBOX_PY
} | sudo -n /usr/bin/python3 -I -c '
import os, sys, tempfile
from pathlib import Path
os.chdir("/")
os.umask(0o077)
with tempfile.TemporaryDirectory(dir="/tmp", prefix="ccbox-apt-") as directory:
    proxy = sys.stdin.readline().strip()
    program = Path(directory, "maintain.py")
    program.write_text(sys.stdin.read())
    exec(compile(program.read_text(), str(program), "exec"), {"__name__":"__main__", "__file__":str(program), "proxy":proxy})
' "$provider" "$action" "$previous" "$expected" "$free"
