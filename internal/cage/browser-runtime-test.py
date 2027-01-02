# Appended to the exact SSH payload by TestBrowserRuntimeSync. All paths are fixtures.
import json
from unittest.mock import patch

old = {"protocol": 1, "app_version": "1.4.1",
       "revision": "93bace504515850077064504ff504fafed51900583effb3e3830ac7d7d3507ae"}
assert compatible_browser(old, plugin)
for version in plugin["compatible"]:
    for rev in plugin["compatible"][version]:
        assert compatible_browser(dict(old, app_version=version, revision=rev), plugin)
for bad in (None, {}, [], dict(old, protocol=2), dict(old, updating=True),
            dict(old, app_version="1.2.1"), dict(old, revision="unknown")):
    assert not compatible_browser(bad, plugin)

with tempfile.TemporaryDirectory() as home:
    root = Path(home)
    agent = root / "lib/cage-browser-agent.mjs"
    agent.parent.mkdir()
    agent.write_text("legacy")
    manifest = root / "etc/components.json"
    manifest.parent.mkdir()
    manifest.write_text(json.dumps(old))
    marker = manifest.with_suffix(".updating")
    profile = root / "home/platform-profiles/claude/Default/Cookies"
    profile.parent.mkdir(parents=True)
    profile.write_text("session")
    run = root / "run"
    run.mkdir()
    conf = run / "drop/ccbox-translation.conf"
    files = (agent,manifest,profile)
    initial = [p.read_bytes() for p in files]

    def stage():
        return stage_browser(plugin, agent, manifest, run, conf)
    checks = subprocess.run
    calls = []
    def simulate(args, **kw):
        calls.append(args)
        if args[0] == "systemctl":
            return subprocess.CompletedProcess(args, 0, stdout=str(conf)+"\n")
        assert args[:2] == ["/usr/bin/node", "--check"]
        return checks(["node", "--check", args[2]], **kw)

    with patch.object(subprocess,"run",simulate), patch("os.geteuid",return_value=agent.stat().st_uid,create=True):
        marker.touch()
        assert not stage() and not conf.exists()
        marker.unlink()
        manifest.write_text("{}")
        assert not stage() and not conf.exists()
        manifest.write_text(json.dumps(old))
        assert stage()
        config = conf.read_text()
        assert "BindReadOnlyPaths=" in config and str(agent) in config
        bundle = Path(config.split("BindReadOnlyPaths=")[1].split(":"+str(agent))[0])
        body = bundle.read_text(encoding="utf-8")
        assert '"/platform-users"' in body and '"/platform-account-new"' in body
        assert plugin["revision"] in body and "browserRuntime" in body
        assert str(bundle.parent.as_posix()) + "/browser-platform.mjs" in body
        assert (bundle.parent/"browser-platform.mjs").read_bytes() == Path("browser-platform.mjs").read_bytes()
        assert (bundle.parent/"browser-phone-network.mjs").exists()
        assert (bundle.parent/"browser-inline.mjs").exists()
        calls.clear()
        assert stage() and len(calls) == 1 and "DropInPaths" in calls[0]
        (bundle.parent/"browser-platform.mjs").write_text("broken")
        assert stage() and (bundle.parent/"browser-platform.mjs").read_bytes() == Path("browser-platform.mjs").read_bytes()
        conf.unlink()
        with patch.object(subprocess, "run", side_effect=RuntimeError("reload failed")):
            try:
                stage()
            except RuntimeError:
                pass
            else:
                raise AssertionError("failed reload accepted")
        assert not conf.exists()
        assert stage()
        assert initial == [p.read_bytes() for p in files]
        with patch.object(subprocess, "run", return_value=subprocess.CompletedProcess([], 0, stdout="active\n")), \
                patch("__main__.stage_browser", side_effect=AssertionError("running session touched")):
            prepare(plugin)
