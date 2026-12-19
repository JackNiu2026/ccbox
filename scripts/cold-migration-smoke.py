"""Run migration on two independent offline Linux hosts with synthetic data."""
import argparse
import base64
import os
from pathlib import Path
import re
import subprocess
import tempfile


ROOT = Path(__file__).resolve().parents[1]


def make_initramfs(directory, package):
    with (directory / "ram").open("wb") as out:
        def align():
            out.write(bytes(-out.tell() % 4))

        def entry(name, mode, data=b"", major=0, minor=0):
            # Linux initramfs uses the newc CPIO format.
            fields = (1, mode, 0, 0, 1, 0, len(data), 0, 0, major, minor, len(name) + 1, 0)
            header = "070701" + "".join(f"{n:08x}" for n in fields)
            out.write((header + name + "\0").encode("ascii"))
            align()
            out.write(data)
            align()

        entry("dev", 0o40755)
        entry("dev/console", 0o20600, major=5, minor=1)
        for name in ("init", "test"):
            entry(name, 0o100755, (directory / name).read_bytes())
        if package:
            entry("from-a.ccbox", 0o100600, package)
        entry("TRAILER!!!", 0)


def boot(directory, args, package=None):
    make_initramfs(directory, package)
    qemu = args.qemu_dir / ("qemu-system-x86_64.exe" if os.name == "nt" else "qemu-system-x86_64")
    command = [
        qemu.resolve(), "-L", (args.qemu_dir / "share").resolve(),
        "-machine", "pc,accel=tcg", "-smp", "2", "-cpu", "max", "-m", "1024",
        "-display", "none", "-net", "none", "-serial", "stdio", "-monitor", "none",
        "-no-reboot", "-kernel", args.kernel.resolve(), "-initrd", "ram",
        "-append", "console=ttyS0 quiet panic=1 random.trust_cpu=on rdinit=/init",
    ]
    result = subprocess.run(command, cwd=directory, stdout=subprocess.PIPE,
                            stderr=subprocess.STDOUT, timeout=420)
    log = result.stdout.decode(errors="replace").replace("\r", "")
    print(re.sub(r"ARCHIVE .*", "[encrypted fixture]", log), flush=True)
    if result.returncode or "HOST_SUCCESS" not in log or "--- PASS: TestColdMigrationExternalHost" not in log:
        raise RuntimeError("host test did not complete")
    return log


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--kernel", type=Path, required=True, help="trusted x86_64 Linux bzImage")
    parser.add_argument("--qemu-dir", type=Path, required=True, help="directory with QEMU and share/")
    args = parser.parse_args()
    env = dict(os.environ, GOOS="linux", GOARCH="amd64", CGO_ENABLED="0")
    with tempfile.TemporaryDirectory() as tmp:
        directory = Path(tmp).resolve()
        subprocess.run(["go", "build", "-ldflags=-s -w", "-o", directory / "init",
                        "./scripts/testdata/cold-migration"], cwd=ROOT, env=env, check=True)
        subprocess.run(["go", "test", "-c", "-tags=ccbox_cold_smoke", "-ldflags=-s -w",
                        "-o", directory / "test", "./internal/workbench"], cwd=ROOT, env=env, check=True)
        first = boot(directory, args)
        package = base64.b64decode(re.search(r"^ARCHIVE (.+)$", first, re.M)[1], validate=True)
        second = boot(directory, args, package)
        if re.search(r"HOSTBOOT .+", first)[0] == re.search(r"HOSTBOOT .+", second)[0]:
            raise RuntimeError("same boot ID")
        if re.search(r"VMRESULT .+", first)[0] != re.search(r"VMRESULT .+", second)[0]:
            raise RuntimeError("mismatched VM name, identity, disk or key material")
        print("Independent host migration passed")


if __name__ == "__main__":
    main()
