"""Opt-in, offline CLI contract test. Run inside an isolated Linux test guest."""
import http.server
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import threading
import unittest
import uuid
from unittest.mock import patch

import cli_channel


class LocalMessages(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_POST(self):
        request = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        if self.path.startswith("/v1/messages/count_tokens"):
            self.send_response(200)
            self.end_headers()
            self.wfile.write(b'{"input_tokens":42}')
            return
        if not self.path.startswith("/v1/messages"):
            self.send_error(404)
            return

        history = json.dumps(request["messages"])
        label = next((name for name in ("task-qa1", "task-qa2") if "start-" + name in history), "unknown")
        answer = "reply-" + label
        if "resume-fixture" in history:
            answer = "resumed-" + label if answer in history else "no-history"
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()

        def event(kind, **fields):
            fields["type"] = kind
            self.wfile.write(f"event: {kind}\ndata: {json.dumps(fields)}\n\n".encode())
            self.wfile.flush()

        event("message_start", message=dict(
            id="msg_" + uuid.uuid4().hex, type="message", role="assistant", model=request["model"],
            content=[], stop_reason=None, stop_sequence=None, usage=dict(input_tokens=50, output_tokens=1)))
        event("content_block_start", index=0, content_block=dict(type="text", text=""))
        event("content_block_delta", index=0, delta=dict(type="text_delta", text=answer))
        event("content_block_stop", index=0)
        event("message_delta", delta=dict(stop_reason="end_turn", stop_sequence=None), usage=dict(output_tokens=4))
        event("message_stop")


@unittest.skipUnless(sys.platform == "linux" and os.getenv("CCBOX_TEST_WORKTREE_CLAUDE"),
                     "set CCBOX_TEST_WORKTREE_CLAUDE in a disposable Linux guest")
class LiveWorktreeTest(unittest.TestCase):
    def test_parallel_creation_and_resume(self):
        binary = Path(os.environ["CCBOX_TEST_WORKTREE_CLAUDE"])
        self.assertTrue(binary.is_absolute() and binary.is_file())
        with tempfile.TemporaryDirectory(dir=Path.home()) as folder:
            home = Path(folder).resolve()
            server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), LocalMessages)
            self.addCleanup(server.server_close)
            threading.Thread(target=server.serve_forever, daemon=True).start()
            self.addCleanup(server.shutdown)
            env = dict(HOME=str(home), PATH="/usr/local/bin:/usr/bin:/bin",
                       CLAUDE_CONFIG_DIR=str(home / "config"), DISABLE_AUTOUPDATER="1",
                       CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC="1",
                       ANTHROPIC_BASE_URL=f"http://127.0.0.1:{server.server_port}",
                       ANTHROPIC_API_KEY="sk-ant-fixture-only", NO_PROXY="127.0.0.1,localhost",
                       HTTP_PROXY="http://127.0.0.1:1", HTTPS_PROXY="http://127.0.0.1:1")
            with patch.dict(os.environ, env, clear=True):
                self.exercise(binary, home / "fixture")

    def exercise(self, binary, root):
        root.mkdir()
        original = Path.cwd()
        try:
            os.chdir(root)
            def git(*args):
                subprocess.run(["git", *args], check=True, timeout=25, capture_output=True)

            git("init", "-q", "-b", "main")
            git("config", "user.email", "qa@example.test")
            git("config", "user.name", "QA")
            (root / "file").write_text("clean")
            git("add", "file")
            git("commit", "-qm", "seed")
            running = []
            try:
                for name in ("task-qa1", "task-qa2"):
                    query = dict(worktree_base=str(root), worktree=name, new_worktree=True, workspace=str(root))
                    session = str(uuid.uuid4())
                    args = cli_channel.worktree_launch_args(query)
                    process = subprocess.Popen([binary, "-p", "--session-id", session, *args, "start-" + name],
                                               stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                                               stderr=subprocess.PIPE, text=True)
                    running.append((name, query, session, process))
                for name, query, session, process in running:
                    output, errors = process.communicate(timeout=300)
                    self.assertEqual(process.returncode, 0, errors[:400])
                    self.assertIn("reply-" + name, output)
                    tree = root / ".claude" / "worktrees" / name
                    self.assertEqual(cli_channel.worktree_status(query), "busy")
                    query.update(workspace=str(tree), new_worktree=False)
                    os.chdir(tree)
                    self.assertEqual(cli_channel.worktree_launch_args(query), [])
                    self.assertEqual((tree / "file").read_text(), "clean")
                    (tree / "file").write_text(name)
                    result = subprocess.run([binary, "-p", "--resume", session, "resume-fixture"],
                                            timeout=240, stdin=subprocess.DEVNULL, capture_output=True, text=True)
                    self.assertEqual(result.returncode, 0, result.stderr[:400])
                    self.assertIn("resumed-" + name, result.stdout)
                    print("Verified creation, registration and original history for", name, flush=True)
                    os.chdir(root)
                self.assertEqual((root / "file").read_text(), "clean")
                for name, query, _, _ in running:
                    self.assertEqual((Path(query["workspace"]) / "file").read_text(), name)
            finally:
                for _, _, _, process in running:
                    if process.poll() is None:
                        process.kill()
                        process.communicate()
        finally:
            os.chdir(original)


if __name__ == "__main__":
    unittest.main()
