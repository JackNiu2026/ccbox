"""Isolated tests for the guest memory protocol, using a disposable home."""
import base64
import os
from pathlib import Path
import runpy
import tempfile
import time
import unittest
from unittest.mock import patch

run = runpy.run_path(Path(__file__).with_name("memory_guest.py"))["run"]


class MemoryGuestTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.home = Path(tmp.name).resolve()
        home = patch.object(Path, "home", return_value=self.home)
        home.start()
        self.addCleanup(home.stop)
        self.addCleanup(os.umask, os.umask(0o077))

    def test_pages_across_projects_and_exact_boundary(self):
        for name in ("z", "a"):
            folder = self.home / ".claude" / "projects" / name / "memory"
            folder.mkdir(parents=True)
            for i in range(4):
                (folder / f"{i}.md").write_text("note")
        req = dict(op="list", accounts=["default"], limit=2)
        names = []
        for _ in range(5):
            page = run(req)
            self.assertLessEqual(len(page["files"]), 2)
            self.assertEqual(page["skipped"], 0)
            names.extend((f["project"], f["name"]) for f in page["files"])
            if not page.get("next"):
                break
            req["after"] = page["next"]
        self.assertEqual(names, [(p, f"{i}.md") for p in ("a", "z") for i in range(4)])

    def test_pages_past_legacy_limit(self):
        folder = self.home / ".claude/projects/demo/memory"
        folder.mkdir(parents=True)
        for i in range(4101):
            (folder / f"{i:04}.md").write_bytes(b"x")
        req = dict(op="list", accounts=["default"])
        self.assertEqual(len(run(req)["files"]), 4096)
        names = []
        for _ in range(9):
            page = run(dict(req, limit=512))
            names.extend(f["name"] for f in page["files"])
            self.assertEqual(page["skipped"], 0)
            if not page.get("next"):
                break
            req["after"] = page["next"]
        self.assertEqual(names, [f"{i:04}.md" for i in range(4101)])

    def test_abandoned_transfer_cleanup_is_scoped(self):
        namespace = "a" * 32
        request = dict(op="put", id="f"*64, namespace=namespace, offset=0, total=4,
                       data=base64.b64encode(b"xy").decode())
        for ident in ("1", "2"):
            run(dict(request, transfer=ident * 64))
        root = self.home / ".local/share/ccbox/memory-backups" / namespace
        stale = root / ("." + "1"*64 + ".part")
        fresh = root / ("." + "2"*64 + ".part")
        keep = root / ".user.part"
        keep.write_text("private")
        old = time.time() - 48 * 3600
        for path in (stale, keep):
            os.utime(path, (old, old))
        run(dict(op="list", accounts=["default"], namespace=namespace))
        self.assertFalse(stale.exists())
        self.assertTrue(keep.exists())
        self.assertTrue(fresh.exists())
        run(dict(request, transfer="2"*64, offset=2))
        self.assertEqual((root / ("f"*64 + ".bin")).read_bytes(), b"xyxy")


if __name__ == "__main__":
    unittest.main()
