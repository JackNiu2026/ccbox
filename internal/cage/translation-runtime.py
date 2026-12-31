"""Stage the bundled Claude adapter for this boot only, before browser launch."""
import os
from pathlib import Path
import subprocess
import tempfile


def adapt(source, plugin):
    # Keep the installed controller, profile paths, imports and other actions.
    # Unknown layouts are left alone. Never execute controller code as root.
    assist = '      if (req.url === "/assist") {'
    reply = '      if (req.url === "/claude-reply") {'
    doc = '      document: documents.get(t.targetId) || "",'
    enable = '        await cdp("Page.enable", {}, r.sessionId, 12000);'
    if not plugin["route"] or not plugin["seed"] or any(
        source.count(anchor) != 1 for anchor in (assist, doc, enable)
    ):
        return None
    if reply in source:
        if source.count(reply) != 1 or source.index(reply) > source.index(assist):
            return None
        source = source[:source.index(reply)] + source[source.index(assist):]
    if "inlineTranslation: true" not in source:
        source = source.replace(doc, doc + "\n      inlineTranslation: true,")
    if "frameTree.frame.loaderId" not in source:
        source = source.replace(enable, enable + "\n" + plugin["seed"])
    return source.replace(assist, plugin["route"] + assist)


def publish(path, text):
    with tempfile.NamedTemporaryFile(mode="w", dir=path.parent, delete=False) as f:
        f.write(text)
    try:
        os.chmod(f.name, 0o644)
        os.replace(f.name, path)
    finally:
        Path(f.name).unlink(missing_ok=True)


def prepare(plugin):
    agent = Path("/usr/local/lib/cage-browser-agent.mjs")
    drop = Path("/run/systemd/system/cage-browser.service.d")
    conf = drop / "ccbox-translation.conf"
    if conf.is_file() and not drop.is_symlink():
        conf.unlink()
        subprocess.run(["systemctl", "daemon-reload"], check=True, timeout=10)
    if not agent.is_file() or agent.is_symlink():
        return
    source = agent.read_text()
    if ("inlineTranslation: true" in source and
        all((agent.parent / name).is_file() and
            (agent.parent / name).read_text().rstrip() == plugin[key].rstrip()
            for name, key in (("browser-inline.mjs", "inline"), ("browser-assist.mjs", "assist")))):
        return
    runtime = Path("/run/ccbox-translation")
    adapted = adapt(source, plugin)
    if not adapted:
        return
    for directory in (runtime, drop):
        directory.mkdir(mode=0o755, exist_ok=True)
        if directory.is_symlink() or directory.stat().st_uid or directory.stat().st_mode & 0o022:
            return
    publish(runtime / "browser-inline.mjs", plugin["inline"])
    publish(runtime / "browser-assist.mjs", plugin["assist"])
    publish(runtime / agent.name, adapted)
    for name in ("browser-inline.mjs", "browser-assist.mjs", agent.name):
        subprocess.run(["/usr/bin/node", "--check", str(runtime / name)], check=True, timeout=5)
    # Only this unit sees the temporary file. Its installed executable, service
    # definition, manifest and user data stay untouched.
    publish(conf,
            f"[Service]\nBindReadOnlyPaths=-{runtime / agent.name}:{agent}\n")
    subprocess.run(["systemctl", "daemon-reload"], check=True, timeout=10)
