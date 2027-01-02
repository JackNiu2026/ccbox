"""No guest commands: subprocess calls are forbidden even in unexpected branches."""
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch

BASE = Path(sys.argv.pop(1))
spec = importlib.util.spec_from_file_location("client_install", Path(__file__).with_name("client-app-install.py"))
app = importlib.util.module_from_spec(spec)
spec.loader.exec_module(app)
PROXY = "http://cage-install:" + "a" * 64 + "@127.0.0.1:18961"
GIB = 1 << 30


class Receipt(unittest.TestCase):
    def test_digest_without_python311_file_digest(self):
        with tempfile.TemporaryDirectory(dir=BASE) as scratch:
            path = Path(scratch) / "package"
            with patch.object(hashlib, "file_digest", create=True, side_effect=AttributeError):
                for data in (b"", b"abcd" * 350000 + b"tail"):
                    path.write_bytes(data)
                    self.assertEqual(app.digest(path), hashlib.sha256(data).hexdigest())

    def test_failed_publish_is_retryable(self):
        with tempfile.TemporaryDirectory(dir=BASE) as scratch:
            receipt = Path(scratch) / "approved"
            with patch.object(app.os, "replace", side_effect=OSError("full")):
                with self.assertRaises(OSError):
                    app.save(receipt, "one")
            self.assertEqual(list(Path(scratch).iterdir()), [])
            # The host does not support fsync on directory handles on Windows.
            with patch.object(app, "sync_directory"):
                app.save(receipt, "two")
            self.assertEqual(receipt.read_text(), "two")


class Maintenance(unittest.TestCase):
    provider, arch = "codex", "amd64"

    def setUp(self):
        scratch = tempfile.TemporaryDirectory(dir=BASE)
        self.addCleanup(scratch.cleanup)
        self.base = Path(scratch.name)
        app.ROOT = self.base / "clients"
        app.ROOT.mkdir()
        app.STATUS = self.base / "status"
        app.STATUS.write_text("stable")
        app.SOURCES = (self.base / "apt",)
        app.SOURCES[0].mkdir()
        self.fault = ""
        self.pkg, self.version, self.status = app.REPOS[self.provider][0], "-", ""
        self.committed = self.vendor = 0
        self.marker = app.ROOT / self.provider
        self.interrupted = app.ROOT / (self.provider + ".interrupted")
        self.real_read = Path.read_text
        self.mock(app.subprocess, "run", side_effect=AssertionError("unexpected process"))
        self.mock(app, "run", side_effect=self.run_mock)
        self.mock(app, "save", side_effect=lambda path, value: path.write_text(value))
        self.fingerprint = "1:mock-ctime"
        self.mock(app, "identity", side_effect=lambda pkg: self.fingerprint)
        self.mock(app.os, "access", side_effect=lambda path, mode: str(path) != self.fault)
        self.mock(app.shutil, "which", return_value=True)
        self.mock(app.shutil, "disk_usage", side_effect=lambda p: SimpleNamespace(
            free=0 if str(p) == self.fault else 10*GIB))
        self.mock(Path, "read_text", new=lambda p: self.read_mock(p))
        # Replace only the system path metadata check, retaining ownership logic.
        self.original_stat = Path.stat
        self.mock(Path, "stat", new=lambda p, **kwargs: self.stat_mock(p, **kwargs))
        app.REPOS = dict(app.REPOS)
        app.REPOS[self.provider] = (*app.REPOS[self.provider][:-1], hashlib.sha256(b"key").hexdigest())

    def mock(self, obj, name, **kwargs):
        p = patch.object(obj, name, **kwargs)
        p.start()
        self.addCleanup(p.stop)

    def stat_mock(self, path, **kwargs):
        result = self.original_stat(path, **kwargs)
        if path == app.ROOT or path.parent == app.ROOT:
            return SimpleNamespace(st_uid=0, st_mode=0o40755 if path == app.ROOT else 0o100644)
        return result

    def read_mock(self, path):
        if path == Path("/usr/share/applications/cursor.desktop"):
            return "Name=Grok Build"
        if path == Path("/etc/debian_version"):
            return "13.1"
        if path == Path("/etc/machine-id"):
            return "mock-machine"
        return self.real_read(path)

    def metadata(self, pkg):
        sha = hashlib.sha256(pkg.encode()).hexdigest()
        return (f"Package: {pkg}\nArchitecture: {self.arch}\nVersion: 1.2\nSize: 1048576\n"
                f"Installed-Size: 2048\nSHA256: {sha}\nFilename: pool/{pkg}.deb")

    def run_mock(self, tool, *args, **kwargs):
        if tool == "dpkg":
            return self.arch
        if tool == "systemctl":
            return "inactive"
        if tool == "dpkg-query":
            if "-L" in args:
                return str(Path("/usr/share/cursor/cursor")) if self.provider == "grok" else str(Path("/usr/bin") / self.pkg)
            if args[-1] == self.pkg and self.version != "-":
                return self.status + "\t" + self.version
            return ""
        if tool == "curl":
            if "http://ccbox.invalid/commit" in args:
                return "403" if self.fault == "revoked" else "204"
            self.vendor += 1
            Path(args[-1]).write_bytes(b"bad" if self.fault == "key" else b"key")
            return ""
        if tool == "apt-cache":
            return "\n\n".join(self.metadata(s.split(":")[0].split("=")[0]) for s in args[2:])
        self.assertEqual(tool, "apt-get")
        if args == ("update",):
            self.vendor += 1
            return ""
        if "-s" in args:
            if "remove" in args:
                return f"Remv {self.pkg} [1.2]"
            self.assertIn("gnome-keyring", args)
            return f"Inst {self.pkg} (1.2 vendor [{self.arch}])\nInst xauth (1.2 Debian [{self.arch}])"
        if "--print-uris" in args:
            vendor = app.REPOS[self.provider][2]
            dep = vendor if self.fault == "origin" else "https://deb.debian.org/debian"
            return (f"'{vendor}/main.deb' {self.pkg}_1.2_{self.arch}.deb 1048576 SHA256:a\n"
                    f"'{dep}/dep.deb' xauth_1.2_{self.arch}.deb 1048576 SHA256:b")
        if "--download-only" in args:
            for pkg in (self.pkg, "xauth"):
                (app.WORK / "archives" / pkg).write_bytes(pkg.encode())
            return ""
        self.assertIn("--no-download", args)
        if self.provider == "grok":
            override = app.WORK / "debconf.dat"
            self.assertIn(str(override), app.ENV["DEBCONF_DB_OVERRIDE"])
            self.assertIn("Value: false", override.read_text())
        config = (app.WORK / "apt.conf").read_text()
        for rule in ("Dir::Etc::parts", "Dir::Etc::main", "DPkg::Pre-Install-Pkgs", 'Version "2"',
                     'DPkg::ConfigurePending "false"', 'PackageManager::Configure "all"'):
            self.assertIn(rule, config)
        plan = json.loads((app.WORK / "approved.json").read_text())
        actions = "VERSION 2\nfoo=bar\n\n"
        if "remove" in args:
            actions += f"{self.pkg} 1.2 > - **REMOVE**\n"
        else:
            for pkg in (self.pkg, "xauth"):
                old = self.version if pkg == self.pkg else "-"
                actions += f"{pkg} {old} < 1.2 {app.WORK / 'archives' / pkg}\n{pkg} {old} < 1.2 **CONFIGURE**\n"
        if self.fault == "extra":
            actions += "systemd 1 > - **REMOVE**\n"
        if self.fault == "configure":
            actions += "systemd 1 = 1 **CONFIGURE**\n"
        if self.fault == "implicit":
            actions = "\n".join(line for line in actions.splitlines() if "**CONFIGURE**" not in line)
        if self.fault == "status":
            app.STATUS.write_text("changed")
        if self.fault == "deps":
            actions = actions.replace("xauth - < 1.2", "xauth - < 1.3")
        if self.fault == "checksum":
            (app.WORK / "archives" / "xauth").write_bytes(b"drift")
        app.approve(plan, actions)
        self.committed += 1
        if self.fault == "persistent":
            (app.SOURCES[0] / "unwanted.list").write_text("changed")
        if self.fault == "disconnect":
            self.version, self.status = "1.2", "install ok unpacked"
            app.bind_result(plan)
            raise app.Failure("COMMIT")
        self.version, self.status = ("-", "") if "remove" in args else ("1.2", "install ok installed")
        app.bind_result(plan)
        return ""

    def apply(self, action, tx="", free=10*GIB):
        app.WORK = Path(tempfile.mkdtemp(dir=self.base))
        return app.maintain(self.provider, action, self.version, tx, free, PROXY)

    def test_install_repair_remove(self):
        plan = self.apply("check").split()
        self.assertEqual(plan[3:6], ["2097152", "4096", "2"])
        self.assertEqual(self.apply("install", plan[1]), "DONE")
        self.assertEqual(self.marker.read_text(), "1.2\n1:mock-ctime\n")
        self.assertEqual(self.apply("repair", self.apply("check").split()[1]), "DONE")
        self.vendor = 0
        removal = self.apply("check-remove").split()
        self.assertEqual(removal[0], "REMOVE")
        self.fault = "extra"
        with self.assertRaisesRegex(app.Failure, "DRIFT"):
            self.apply("remove", removal[1])
        self.fault = ""
        self.assertEqual(self.apply("remove", removal[1]), "DONE")
        self.assertEqual(self.vendor, 0)
        self.assertFalse(self.marker.exists())

    def test_commit_veto(self):
        tx = self.apply("check").split()[1]
        for self.fault in ("extra", "deps", "checksum", "configure", "revoked", "status"):
            with self.subTest(self.fault), self.assertRaises(app.Failure):
                self.apply("install", tx)
        self.assertEqual(self.committed, 0)
        self.assertFalse(self.interrupted.exists())

    def test_unrelated_pending_veto_and_implicit_configuration(self):
        app.STATUS.write_text("Package: other\nStatus: install ok unpacked\n")
        with self.assertRaisesRegex(app.Failure, "CONFLICT"):
            self.apply("check")
        app.STATUS.write_text("Package: other\nStatus: install ok installed\n")
        self.fault = "implicit"
        self.assertEqual(self.apply("install", self.apply("check").split()[1]), "DONE")

    def test_untrusted_sources_and_insufficient_space(self):
        for self.fault in ("origin", "key", "/", "/usr", "/var", "/usr/bin/chromium",
                           "/usr/local/bin/cage-input-session"):
            with self.subTest(self.fault), self.assertRaises(app.Failure):
                self.apply("check")
        self.fault = ""
        with self.assertRaisesRegex(app.Failure, "HOST_SPACE"):
            self.apply("check", free=513 << 20)

    def test_persistent_change(self):
        tx = self.apply("check").split()[1]
        self.fault = "persistent"
        with self.assertRaisesRegex(app.Failure, "SOURCE_CHANGED"):
            self.apply("install", tx)
        self.assertFalse(self.marker.exists())

    def test_interruption_never_promotes_or_removes(self):
        self.fault = "disconnect"
        tx = self.apply("check").split()[1]
        with self.assertRaisesRegex(app.Failure, "COMMIT"):
            self.apply("install", tx)
        self.assertTrue(self.interrupted.exists())
        self.assertFalse(self.marker.exists())
        self.fault = ""
        with self.assertRaisesRegex(app.Failure, "STATE"):
            self.apply("check-remove")
        self.assertEqual(self.apply("repair", self.apply("check").split()[1]), "DONE")
        self.assertFalse(self.interrupted.exists())
        self.assertTrue(self.marker.exists())

    def test_legacy_pending_is_external(self):
        (app.ROOT / (self.provider + ".pending")).write_text("1.2")
        self.version, self.status = "1.2", "install ok installed"
        with self.assertRaisesRegex(app.Failure, "STATE"):
            self.apply("check")

    def test_manual_reinstall_never_owned(self):
        self.apply("install", self.apply("check").split()[1])
        self.fingerprint = "2:manual-install"
        with self.assertRaisesRegex(app.Failure, "STATE"):
            self.apply("check-remove")
        self.marker.replace(self.interrupted)
        with self.assertRaisesRegex(app.Failure, "STATE"):
            self.apply("check")


class GrokOwnership(unittest.TestCase):
    def test_never_adopt_external_cursor(self):
        for foreign in ("/usr/bin/cursor", "/usr/bin/grok-build", "/usr/share/cursor",
                        "/usr/share/applications/cursor.desktop"):
            with patch.object(Path, "exists", lambda p: p == Path(foreign)), patch.object(Path, "is_symlink", return_value=False):
                with self.assertRaisesRegex(app.Failure, "CONFLICT"):
                    app.check_grok_paths("-")
        with patch.object(Path, "is_symlink", return_value=True), patch.object(app.os, "readlink", return_value="/other"):
            with self.assertRaisesRegex(app.Failure, "CONFLICT"):
                app.check_grok_paths("3.37")


class GrokMaintenance(Maintenance):
    provider = "grok"

    def setUp(self):
        super().setUp()
        self.mock(app, "check_grok_paths", return_value=None)
        real_is_file = Path.is_file
        self.mock(Path, "is_file", new=lambda p: p == Path("/usr/share/debconf/confmodule") or real_is_file(p))


class AntigravityMaintenance(Maintenance):
    provider, arch = "antigravity", "arm64"


if __name__ == "__main__":
    unittest.main()
