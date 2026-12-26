"""Run the input probe logic in isolation without installing or starting IBus."""
import ast
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import Mock

tree = ast.parse(Path(__file__).with_name("native-ime.py").read_text(encoding="utf-8"))
tree.body = [n for n in tree.body if isinstance(n, ast.ClassDef) and n.name == "Engine"]
IBus = SimpleNamespace(Engine=object, ModifierType=SimpleNamespace(RELEASE_MASK=1 << 30))
GLib = Mock()
probe_key, probe_wait, send_probe = 0xffd5, 0.3, Mock()
exec(compile(tree, "<engine>", "exec"))
active = engine = object.__new__(Engine)
engine.probe_waiters, engine.probe_pressed = [], False
answers = []
engine.probe(answers.append)
engine.probe(answers.append)
send_probe.assert_called_once()
assert engine.do_process_key_event(probe_key, 0, 0)
assert answers == [True, True]
engine.probe(answers.append)
assert engine.do_process_key_event(probe_key, 0, IBus.ModifierType.RELEASE_MASK)
assert len(answers) == 2
active = None
engine.finish_probe(True)
assert answers == [True, True, False]
