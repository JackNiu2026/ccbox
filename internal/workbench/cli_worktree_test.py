import importlib.util
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("channel", Path(__file__).with_name("cli_channel.py"))
channel = importlib.util.module_from_spec(spec)
channel._controller_context = {"CAGE_CLI_STATE_ROOT": tempfile.gettempdir()}
spec.loader.exec_module(channel)


class WorktreeTest(unittest.TestCase):
    def test_registration_and_handoff(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder).resolve()
            def git(*args):
                subprocess.run(["git", "-C", str(root), *args], check=True, capture_output=True)

            q = {"worktree_base": str(root), "worktree": "Fix-1", "new_worktree": True}
            self.assertNotEqual(channel.worktree_status(q), "ok")
            git("init", "-q")
            self.assertNotEqual(channel.worktree_status(q), "ok")
            git("-c", "user.email=test@localhost", "-c", "user.name=Test", "-c", "commit.gpgSign=false", "commit", "--allow-empty", "-m", "seed")
            self.assertEqual(channel.worktree_status(q), "ok")
            for bad in ["../x", "con", "NUL", "123", "0;echo", "-dash", "a.b", "PRN", "/tmp/else"]:
                self.assertNotEqual(channel.worktree_status({**q, "worktree": bad}), "ok")
            tree = root / ".claude/worktrees/Fix-1"
            with patch.object(Path, "cwd", return_value=root):
                self.assertEqual(channel.worktree_launch_args(q), ["--worktree", "Fix-1"])
            git("worktree", "add", "-b", "worktree-Fix-1", str(tree))
            self.assertEqual(channel.worktree_status(q), "busy")
            q.update(new_worktree=False, workspace=str(tree))
            self.assertEqual(channel.worktree_status(q), "ok")
            self.assertNotEqual(channel.worktree_status({**q, "workspace": str(root)}), "ok")
            self.assertNotEqual(channel.worktree_status({**q, "workspace": str(tree / "missing")}), "ok")
            with patch.object(Path, "cwd", return_value=tree):
                self.assertEqual(channel.worktree_launch_args(q), [])
            (tree / "src").mkdir()
            self.assertEqual(channel.worktree_status({**q, "workspace": str(tree / "src")}), "ok")
            git("worktree", "move", str(tree), str(root / "newname"))
            tree.mkdir()
            (tree / ".git").write_text((root / "newname" / ".git").read_text())
            self.assertNotEqual(channel.worktree_status(q), "ok")
