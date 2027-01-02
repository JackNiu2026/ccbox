"""Stage the bundled Claude adapter for this boot only, before browser launch."""
import json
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
    with tempfile.NamedTemporaryFile(mode="w", dir=path.parent, delete=False, encoding="utf-8", newline="") as f:
        f.write(text)
    try:
        os.chmod(f.name, 0o644)
        os.replace(f.name, path)
    finally:
        Path(f.name).unlink(missing_ok=True)


def compatible_browser(manifest, plugin):
    return (isinstance(manifest, dict) and manifest.get("protocol") == 1
            and not manifest.get("updating")
            and isinstance(manifest.get("app_version"), str)
            and manifest.get("revision") in plugin["compatible"].get(manifest["app_version"], ()))


def safe_runtime_directory(path):
    try:
        path.mkdir(mode=0o755)
    except FileExistsError:
        pass
    else:
        # sudo may have inherited a private umask. The browser runs unprivileged.
        path.chmod(0o755)
    st = path.lstat()
    if (path.is_symlink() or not path.is_dir() or st.st_uid != os.geteuid()
            or (os.name == "posix" and st.st_mode & 0o022)):
        raise RuntimeError("unsafe CCBox runtime directory")


def stage_browser(plugin, agent, manifest, run, conf):
    # Load the host's browser only inside this unit's mount namespace. Never
    # promote the whole guest manifest or touch browser profiles and keyrings.
    pending = manifest.with_suffix(".updating")
    if (pending.exists() or pending.is_symlink() or manifest.is_symlink()
            or not manifest.is_file() or agent.is_symlink() or not agent.is_file()):
        return False
    record = manifest.read_bytes()
    if not compatible_browser(json.loads(record), plugin):
        return False
    runtime = run / ("ccbox-browser-" + plugin["revision"])
    safe_runtime_directory(runtime)
    safe_runtime_directory(conf.parent)
    if conf.is_symlink():
        raise RuntimeError("invalid CCBox drop-in")
    entry = runtime / agent.name
    config = f"[Service]\nBindReadOnlyPaths={entry}:{agent}\n"
    sources = plugin["files"].copy()
    for name in sources:
        sources[agent.name] = sources[agent.name].replace(
            f'"./{name}"', f'"{runtime.as_posix()}/{name}"')
    changed = False
    for name, text in sources.items():
        target = runtime / name
        if target.is_symlink():
            raise RuntimeError("invalid CCBox module")
        if target.is_file() and target.read_bytes() == text.encode():
            continue
        publish(target, text)
        if target.read_bytes() != text.encode():
            raise RuntimeError("incomplete CCBox module")
        changed = True
    if not changed and conf.is_file() and conf.read_text() == config:
        # An interruption between publish and daemon-reload may leave the
        # drop-in on disk but absent from systemd's loaded unit.
        loaded = subprocess.run(["systemctl", "show", "-p", "DropInPaths", "--value", "cage-browser.service"],
                                check=True, timeout=10, text=True, capture_output=True)
        if str(conf) in loaded.stdout.splitlines() or str(conf) in loaded.stdout.split():
            return True
    # Check the entire bundle before atomically publishing its entry point.
    # Recheck even unchanged files after a previous interrupted validation.
    for name in sources:
        subprocess.run(["/usr/bin/node", "--check", str(runtime / name)], check=True, timeout=10)
    if pending.exists() or pending.is_symlink() or manifest.read_bytes() != record:
        raise RuntimeError("guest maintenance in progress")
    publish(conf, config)
    try:
        subprocess.run(["systemctl", "daemon-reload"], check=True, timeout=10)
    except Exception:
        conf.unlink(missing_ok=True)
        raise
    return True


def prepare(plugin):
    agent = Path("/usr/local/lib/cage-browser-agent.mjs")
    drop = Path("/run/systemd/system/cage-browser.service.d")
    conf = drop / "ccbox-translation.conf"
    if drop.is_symlink() or conf.is_symlink():
        raise RuntimeError("invalid browser runtime directory")
    state = subprocess.run(["systemctl", "show", "-p", "ActiveState", "--value", "cage-browser.service"],
                           check=True, timeout=10, text=True, capture_output=True)
    if state.stdout.strip() not in ("inactive", "failed"):
        return
    manifest = Path("/etc/claude-cage/components.json")
    try:
        if stage_browser(plugin, agent, manifest, Path("/run"), conf):
            return
    except Exception:
        # A failed or interrupted staging must use the original controller.
        conf.unlink(missing_ok=True)
        subprocess.run(["systemctl", "daemon-reload"], check=True, timeout=10)
        raise
    if conf.is_file() and not drop.is_symlink():
        conf.unlink()
        subprocess.run(["systemctl", "daemon-reload"], check=True, timeout=10)
    pending = manifest.with_suffix(".updating")
    if pending.exists() or pending.is_symlink() or manifest.is_symlink():
        return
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
