"""The guest browser MCP must be testable without a VM or a Claude login."""
import importlib.util
import base64
import os
import subprocess
import json
import uuid
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch
import sys
import time

spec = importlib.util.spec_from_file_location("channel", Path(__file__).with_name("cli_channel.py"))
channel = importlib.util.module_from_spec(spec)
with patch.dict(sys.modules, {"fcntl": object()}), patch.object(sys, "dont_write_bytecode", True):
    # The file adapter and protocol tests don't use the Windows guest runtime.
    if sys.platform == "win32":
        with patch.dict("os.environ", {"CAGE_CLI_STATE_ROOT":tempfile.gettempdir()}), patch("runpy.run_path", return_value={"FileLock": object()}):
            spec.loader.exec_module(channel)
    else:
        spec.loader.exec_module(channel)


class BrowserTest(unittest.TestCase):
    def setUp(self):
        self.assertTrue(hasattr(channel, "BrowserTools"), "no opt-in tools")
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.root = Path(folder.name).resolve()
        self.messages = []
        self.tools = channel.BrowserTools(self.root, self.messages.append)

    def call(self, op, **args):
        self.tools.call(1, {"name": "browser_" + op, "arguments": args})

    def result(self):
        for _ in range(100):
            if self.messages:
                return self.messages.pop()["result"]
            time.sleep(.02)
        self.fail("tool never returned")

    def test_once_and_cancel(self):
        self.call("snapshot")
        task = self.tools.exchange({"step":"poll"})
        self.assertEqual(task["op"], "snapshot")
        self.assertFalse(self.tools.exchange({"step":"claim","request":"stale"}))
        self.assertTrue(self.tools.exchange({"step":"claim","request":task["request"]}))
        self.assertFalse(self.tools.exchange({"step":"claim","request":task["request"]}))
        self.tools.exchange({"step":"finish","request":task["request"],"text":"visible"})
        self.assertEqual(self.result()["content"][0]["text"], "visible")
        self.call("click", ref="1-ABC")
        self.tools.cancel(1)
        self.assertFalse(self.tools.exchange({"step":"poll"}))

    def test_project(self):
        (self.root/"demo.txt").write_text("example")
        self.call("upload", file="demo.txt", ref="1-ABC")
        task = self.tools.exchange({"step":"poll"})
        self.assertEqual(base64.b64decode(task["data"]), b"example")
        self.tools.cancel(1)
        self.messages.clear()
        for bad in ("../outside.txt","C:/secrets.txt",".env","a.exe","abc/def.txt","CON.txt"):
            self.call("save", file=bad)
            self.assertTrue(self.result()["isError"])
        self.call("save", file="report.txt")
        req = self.tools.exchange({"step":"poll"})["request"]
        self.tools.exchange({"step":"claim","request":req})
        self.tools.exchange({"step":"finish","request":req,"text":"example"})
        self.assertFalse(self.result().get("isError"))
        self.assertEqual((self.root/"report.txt").read_text(),"example")
        self.call("save", file="demo.txt")
        self.assertTrue(self.result()["isError"])
        self.assertEqual((self.root/"demo.txt").read_text(),"example")

    def test_approval_revalidates_file_before_claim(self):
        path = self.root / "demo.txt"
        for change in ("edit", "replace", "delete", "link"):
            with self.subTest(change=change):
                path.write_bytes(b"first")
                info = path.stat()
                self.call("upload", file=path.name, ref="1-ABC")
                req = self.tools.exchange({"step":"poll"})["request"]
                if change == "edit":
                    path.write_bytes(b"other")
                    os.utime(path, ns=(info.st_atime_ns, info.st_mtime_ns))
                elif change == "replace":
                    prior = self.root / "prior"
                    path.rename(prior)
                    path.write_bytes(prior.read_bytes())
                    os.utime(path, ns=(info.st_atime_ns, info.st_mtime_ns))
                elif change == "link":
                    os.link(path, self.root / "alias")
                else:
                    path.unlink()
                self.assertFalse(self.tools.exchange({"step":"claim","request":req}))
                self.assertTrue(self.result()["isError"])
                self.assertIsNone(self.tools.pending)
                self.assertFalse(self.tools.exchange({"step":"claim","request":req}))

    def test_save_rechecks_absence_and_cancel_after_claim(self):
        path = self.root / "demo.txt"
        for stage in ("claim", "finish", "cancel"):
            with self.subTest(stage=stage):
                self.call("save", file=path.name)
                req = self.tools.exchange({"step":"poll"})["request"]
                if stage == "claim":
                    path.write_text("theirs")
                claim = self.tools.exchange({"step":"claim","request":req})
                self.assertEqual(bool(claim), stage != "claim")
                if stage == "cancel":
                    self.tools.cancel(1)
                if stage == "finish":
                    path.write_text("theirs")
                self.tools.exchange({"step":"finish","request":req,"text":"mine"})
                self.assertTrue(self.result()["isError"])
                if stage == "cancel":
                    self.assertFalse(path.exists())
                else:
                    self.assertEqual(path.read_text(), "theirs")
                    path.unlink()

    def test_old_timer_cannot_cancel_reused_rpc_id(self):
        self.call("snapshot")
        timer = self.tools.timer
        self.tools.cancel(1)
        self.assertTrue(self.result()["isError"])
        self.call("snapshot")
        timer.function(*timer.args)
        self.assertTrue(self.tools.exchange({"step":"poll"}))
        self.tools.cancel(1)

    def test_project_replacement_and_links(self):
        folder = self.root / "project"
        folder.mkdir()
        self.tools = channel.BrowserTools(folder, self.messages.append)
        (self.root / "private.txt").write_text("not a project file")
        os.link(self.root / "private.txt", folder / "link.txt")
        self.call("upload", file="link.txt", ref="1-abc")
        self.assertIsNone(self.tools.pending)
        self.assertTrue(self.result()["isError"])
        self.call("save", file="report.txt")
        req = self.tools.exchange({"step":"poll"})["request"]
        self.tools.exchange({"step":"claim","request":req})
        folder.rename(self.root / "previous")
        folder.mkdir()
        self.tools.exchange({"step":"finish","request":req,"text":"example"})
        self.assertTrue(self.result()["isError"])
        self.assertFalse((folder/"report.txt").exists())

    def test_live_channel(self):
        connection, cli = str(uuid.uuid4()), str(uuid.uuid4())
        folder = self.root / connection
        folder.mkdir()
        (folder / "state.json").write_text(json.dumps({"workspace":str(self.root),"cli_id":cli}))
        env = dict(os.environ, CAGE_CLI_STATE_ROOT=str(self.root))
        script = Path(channel.__file__).resolve()
        if os.name != "nt":
            env["HOME"] = str(self.root)
            state = self.root / ".local/share/cage/cli-channels"
            state.mkdir(parents=True)
            folder.rename(state / connection)
        cmd = [sys.executable,"-I",str(script)]
        with subprocess.Popen(cmd+["serve",connection,"browser"],env=env,cwd=self.root,
                              stdin=subprocess.PIPE,stdout=subprocess.PIPE,text=True) as child:
            def mcp(method, ident, params=None):
                child.stdin.write(json.dumps({"jsonrpc":"2.0","method":method,"id":ident,"params":params})+"\n")
                child.stdin.flush()
            def reply():
                return json.loads(child.stdout.readline())["result"]
            def exchange(step, **fields):
                req = dict(action="browser",step=step,connection=connection,cli_id=cli,**fields)
                result = subprocess.run(cmd+["rpc","-"],env=env,cwd=self.root,input=json.dumps(req),
                                        text=True,capture_output=True,check=True,timeout=8)
                return json.loads(result.stdout)
            try:
                mcp("initialize",0)
                self.assertIn("tools",reply()["capabilities"])
                mcp("notifications/initialized",None)
                mcp("tools/list",1)
                self.assertEqual(len(reply()["tools"]),14)
                mcp("tools/call",2,{"name":"browser_snapshot","arguments":{}})
                request = exchange("poll")["task"]["request"]
                self.assertEqual(exchange("claim",request=request)["task"]["op"],"snapshot")
                self.assertFalse(exchange("claim",request=request)["task"])
                self.assertTrue(exchange("finish",request=request,text="sample")["task"]["done"])
                self.assertEqual(reply()["content"][0]["text"],"sample")
                self.assertFalse(exchange("finish",request=request,text="stale")["ok"])
                mcp("tools/call",3,{"name":"browser_save","arguments":{"file":"new.txt"}})
                request = exchange("poll")["task"]["request"]
                self.assertEqual(exchange("claim",request=request)["task"]["op"],"save")
                path = self.root / "new.txt"
                path.write_text("concurrent")
                self.assertFalse(exchange("finish",request=request,text="mine")["ok"])
                self.assertTrue(reply()["isError"])
                self.assertEqual(path.read_text(),"concurrent")
            finally:
                child.stdin.close()
                try:
                    child.wait(timeout=4)
                except subprocess.TimeoutExpired:
                    child.kill()
            self.assertEqual(child.returncode,0)

if __name__ == "__main__":
    unittest.main()
