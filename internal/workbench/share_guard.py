"""Read-only check for the original Linux guest mount. Based on Cage v0.2.9."""
import os
import sys


def check(path, processes):
    if not path.startswith("/") or path == "/" or os.path.realpath(path, strict=True) != path:
        raise ValueError("unexpected path")
    if os.path.ismount(path) or os.listdir(path):
        raise ValueError("mounted or not empty")
    # Same-filesystem bind mounts are not detected by ismount.
    escaped = os.fsencode(path)
    for code in (92, 32, 9, 10):
        escaped = escaped.replace(bytes([code]), b"\\%03o" % code)
    with open("/proc/self/mountinfo", "rb") as mounts:
        if any(row.split()[4] == escaped for row in mounts):
            raise ValueError("already mounted")
    for pid in processes:
        if not pid.isdecimal():
            continue
        base = "/proc/" + pid
        try:
            refs = [base + "/cwd", base + "/root"]
            refs.extend(base + "/fd/" + fd for fd in os.listdir(base + "/fd"))
        except FileNotFoundError:
            continue
        for ref in refs:
            try:
                target = os.readlink(ref)
            except FileNotFoundError:
                continue
            if target == path or target.startswith(path + "/"):
                raise ValueError("directory in use")


if __name__ == "__main__":
    check(sys.argv[1], os.listdir("/proc"))
