"""Offline CCBox memory feasibility checks. Never log or extract user content."""
import argparse
import io
import json
import os
from pathlib import Path
import runpy
import stat
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch
import uuid
import zipfile
import zlib

ROOT = Path(__file__).resolve().parents[1]
MIB = 1024 * 1024


def inspect_zip(source):
    """Check for readable Markdown, not authenticity or import compatibility."""
    with zipfile.ZipFile(source) as archive:
        files = archive.infolist()
        if len(files) > 2048 or sum(f.file_size for f in files) > 32 * MIB:
            raise ValueError
        seen = set()
        notes = 0
        for entry in files:
            name = entry.filename.replace("\\", "/").removesuffix("/")
            if (any(part in ("", ".", "..") for part in name.split("/"))
                    or ":" in name or name.casefold() in seen
                    or stat.S_ISLNK(entry.external_attr >> 16)
                    or entry.flag_bits & 1
                    or entry.compress_type not in (zipfile.ZIP_STORED, zipfile.ZIP_DEFLATED)):
                raise ValueError
            seen.add(name.casefold())
            if entry.is_dir():
                continue
            data = archive.read(entry)  # Reads to EOF so zipfile checks CRC.
            if name.lower().endswith(".md") and data.decode("utf-8-sig").strip():
                notes += 1
        if not notes:
            raise ValueError
        return notes


class MemoryProbe(unittest.TestCase):
    def setUp(self):
        home = Path(self.enterContext(tempfile.TemporaryDirectory())).resolve()
        self.home = home
        self.enterContext(patch.dict(os.environ, {
            "HOME": str(home), "USERPROFILE": str(home),
            "CAGE_CLI_ACCOUNT_ROOT": str(home / "accounts"),
            "CAGE_CLI_SHARED_ROOT": str(home / "shared"),
            "CAGE_CLI_STATE_ROOT": str(home / "channels"),
        }))
        self.assertEqual(Path.home(), home)
        self.account = runpy.run_path(str(ROOT / "internal/cage/claude-account.py"))
        self.channel = runpy.run_path(str(ROOT / "internal/workbench/cli_channel.py"))

    def memory_path(self, account, project):
        # Simulate a non-Git workspace and ignore settings above the fixture.
        base = self.account["profile"](account)
        read_settings = self.account["json_file"]

        def isolated_settings(path):
            return read_settings(path) if path.is_relative_to(self.home) else {}

        with patch.object(Path, "cwd", return_value=project), patch.object(
            subprocess, "run", return_value=subprocess.CompletedProcess([], 1, stdout="")
        ), patch.dict(self.account["shared_launch_arguments_locked"].__globals__,
                      json_file=isolated_settings):
            flags = self.account["shared_launch_arguments"](base, [])
        settings = json.loads(Path(flags[1]).read_text(encoding="utf-8"))
        return Path(settings["autoMemoryDirectory"]).resolve()

    def test_shared_project_and_custom_location(self):
        project = self.home / "work"
        project.mkdir()
        directory = self.memory_path("1" * 24, project)
        self.assertTrue(directory.is_relative_to(self.home / ".claude/projects"))
        self.assertEqual(directory, self.memory_path("2" * 24, project))
        self.assertNotEqual(directory, self.memory_path("1" * 24, self.home))
        custom = self.home / "custom"
        custom.mkdir()
        (self.home / ".claude/settings.json").write_text(
            json.dumps({"autoMemoryDirectory": str(custom)}), encoding="utf-8")
        self.assertEqual(custom, self.memory_path("1" * 24, project))

    def test_restore_index_and_topic_without_overwriting(self):
        incoming, destination = self.home / "incoming", self.home / "destination"
        for folder, text in [(incoming, "source"), (destination, "existing")]:
            folder.mkdir()
            (folder / "MEMORY.md").write_text(f"[{text}](note.md)\n", encoding="utf-8")
            (folder / "note.md").write_text(text, encoding="utf-8")
        self.account["merge_project_memory"](incoming, destination, self.home / "versions")
        copied, = destination.glob("note-*.md")
        self.assertEqual(copied.read_text(), "source")
        self.assertEqual((destination / "note.md").read_text(), "existing")
        self.assertIn(f"[source]({copied.name})", (destination / "MEMORY.md").read_text())

    def test_session_file_and_display_limit(self):
        config = self.home / ".claude"
        project = config / "projects" / "fixture"
        project.mkdir(parents=True)
        sid = str(uuid.uuid4())
        path = project / (sid + ".jsonl")
        with path.open("w", encoding="utf-8") as stream:
            for turn in range(300):
                for role in ("user", "assistant"):
                    row = {"type": role, "sessionId": sid, "uuid": str(uuid.uuid4()),
                           "message": {"role": role, "content": f"{role}-{turn}"}}
                    stream.write(json.dumps(row) + "\n")
        view = self.channel["view"](config, sid)
        self.assertTrue(view["native_history"])
        self.assertEqual(len(view["turns"]), 256)
        self.assertEqual(view["turns"][0]["prompt"], "user-44")
        self.assertEqual(view["turns"][-1]["text"], "assistant-299")
        self.assertEqual(len(path.read_bytes().splitlines()), 600)

    def test_same_session_id_does_not_mix_profiles(self):
        sid = str(uuid.uuid4())
        configs = [self.account["config_directory"](self.account["profile"](account))
                   for account in ("default", "1" * 24)]
        for index, config in enumerate(configs):
            project = config / "projects" / "fixture"
            project.mkdir(parents=True)
            row = {"type": "user", "sessionId": sid, "uuid": str(uuid.uuid4()),
                   "message": {"role": "user", "content": f"profile-{index}"}}
            (project / (sid + ".jsonl")).write_text(json.dumps(row) + "\n", encoding="utf-8")
        for index, config in enumerate(configs):
            turns = self.channel["view"](config, sid)["turns"]
            self.assertEqual([t["prompt"] for t in turns], [f"profile-{index}"])

    def test_markdown_archive_shapes(self):
        for name, body, ok in [
            ("notes/note.md", b"example", True), ("empty.md", b" ", False),
            ("../note.md", b"example", False), ("history.json", b"[]", False),
        ]:
            with self.subTest(name=name):
                buf = io.BytesIO()
                with zipfile.ZipFile(buf, "w", zipfile.ZIP_DEFLATED) as archive:
                    archive.writestr(name, body)
                if ok:
                    self.assertEqual(inspect_zip(buf), 1)
                else:
                    with self.assertRaises(ValueError):
                        inspect_zip(buf)

    def test_corrupt_markdown_is_rejected(self):
        buf = io.BytesIO()
        with zipfile.ZipFile(buf, "w", zipfile.ZIP_STORED) as archive:
            archive.writestr("note.md", b"original")
        with self.assertRaises(zipfile.BadZipFile):
            inspect_zip(io.BytesIO(buf.getvalue().replace(b"original", b"modified")))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--memory-zip", type=Path, help="Optional local ZIP to inspect read-only")
    args = parser.parse_args()
    if args.memory_zip is None:
        return not unittest.TextTestRunner(verbosity=2).run(
            unittest.defaultTestLoader.loadTestsFromTestCase(MemoryProbe)).wasSuccessful()
    try:
        if not args.memory_zip.is_file() or args.memory_zip.stat().st_size > 40 * MIB:
            raise ValueError
        count = inspect_zip(args.memory_zip)
    except (OSError, ValueError, RuntimeError, EOFError, zipfile.BadZipFile, zlib.error):
        print("Unreadable, unsupported, over probe limits, or no nonempty Markdown.", file=sys.stderr)
        return 1
    print(f"Nonempty UTF-8 Markdown files: {count}. Origin and importability unverified.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
