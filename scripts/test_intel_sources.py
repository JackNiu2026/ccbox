"""Exercise the same cached source path as the macOS build, with no network."""
import ast
import hashlib
import io
from pathlib import Path
import shutil
import tarfile
import tempfile
import unittest
import urllib.parse
import zipfile

from intel_sources import verify_sources


class IntelSources(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        (self.root / "downloads").mkdir()
        (self.root / "sources").mkdir()
        script = ast.parse(Path(__file__).with_name("package-intel-macos-runtime.py").read_bytes())
        functions = [node for node in script.body if isinstance(node, ast.FunctionDef)
                     and node.name == "source_archive"]
        self.records = []
        context = dict(globals(), cache=self.root, licenses=self.root, provenance={"sources": self.records})
        exec(compile(ast.Module(body=functions, type_ignores=[]), "source_archive", "exec"), context)
        self.package = context["source_archive"]

    def stage(self, project, binaries, digest=None):
        name = project + "-source.tar.gz"
        cache = self.root / "downloads" / name
        with tarfile.open(cache, "w:gz") as tar:
            for path, data in [("LICENSE", b"notice"), ("src/main.c", b"source"), *binaries]:
                member = tarfile.TarInfo(project + "/" + path)
                member.size = len(data)
                tar.addfile(member, io.BytesIO(data))
        upstream = hashlib.sha256(cache.read_bytes()).hexdigest()
        self.package(name, "https://example.org/" + name, digest or upstream)
        self.assertEqual(hashlib.sha256(cache.read_bytes()).hexdigest(), upstream)
        target = self.root / "sources" / name
        with tarfile.open(target) as tar:
            self.assertEqual(tar.getnames(), [project + "/LICENSE", project + "/src/main.c"])
            self.assertEqual(tar.extractfile(project + "/LICENSE").read(), b"notice")
        self.assertEqual(self.records[-1]["sha256"], hashlib.sha256(target.read_bytes()).hexdigest())
        self.assertEqual(self.records[-1]["upstream_sha256"], upstream)
        self.assertEqual(set(self.records[-1]["excluded_prebuilt"]), {project + "/" + p for p, _ in binaries})

    def stage_opencore(self):
        self.stage("OpenCorePkg-1.0.8", [(p, b"\xcf\xfa\xed\xfe" + bytes(28)) for p in (
            "Debug/GdbSyms/Bin/Ia32_XCODE5/GdbSyms.dll", "Debug/GdbSyms/Bin/X64_XCODE5/GdbSyms.dll",
            "Utilities/CreateVault/RsaTool", "Utilities/LogoutHook/Legacy/nvramdump", "Utilities/TestMacho/kernel")])

    def stage_virtualsmc(self):
        self.stage("VirtualSMC-1.3.8", [("Tools/smcread/libSMC.dylib", b"\xca\xfe\xba\xbe\0\0\0\2" + bytes(48))])

    def test_signing_input(self):
        self.stage_opencore()
        self.stage_virtualsmc()
        with zipfile.ZipFile(io.BytesIO(), "w") as archive:
            for record in self.records:
                name = record["name"]
                for prefix, folder in [("old/", "downloads"), ("new/", "sources")]:
                    archive.writestr(prefix + "licenses/sources/" + name, (self.root / folder / name).read_bytes())
            verify_sources(archive, "new/", self.records)
            with self.assertRaisesRegex(RuntimeError, "Mach-O"):
                verify_sources(archive, "old/", self.records)
            self.records[0]["sha256"] = "0" * 64
            with self.assertRaisesRegex(RuntimeError, "provenance mismatch"):
                verify_sources(archive, "new/", self.records)

    def test_unknown_binary_is_not_silently_removed(self):
        with self.assertRaisesRegex(RuntimeError, "unreviewed"):
            self.stage("OpenCorePkg-1.0.8", [("unreviewed", b"\xcf\xfa\xed\xfe" + bytes(28))])

    def test_original_digest_required(self):
        with self.assertRaisesRegex(RuntimeError, "checksum mismatch"):
            self.stage("OpenCorePkg-1.0.8", [], "0" * 64)


if __name__ == "__main__":
    unittest.main()
