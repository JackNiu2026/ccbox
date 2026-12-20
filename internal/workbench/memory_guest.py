"""Local VM only. Identify files by account, project and leaf, never a caller path."""
import base64
import json
import os
from pathlib import Path
import re
import stat
import sys
import tempfile
import time

CHUNK = 2 << 20
MAX_SESSION = 32 << 20
SESSION = re.compile(r"[0-9a-fA-F]{8}(?:-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}\.jsonl")
ACCOUNT = re.compile(r"default|[a-f0-9]{24}")


def component(value):
    return (isinstance(value, str) and 0 < len(value) <= 255
            and not value.startswith(".") and not value.endswith((" ", "."))
            and not re.search(r'[/\\:\x00-\x1f]', value)
            and not (os.name == "nt" and (os.path.isreserved(value) if hasattr(os.path, "isreserved")
                                          else Path(value).is_reserved())))


def check(path, directory):
    info = path.lstat()
    if (not (stat.S_ISDIR if directory else stat.S_ISREG)(info.st_mode)
            or getattr(info, "st_file_attributes", 0) & stat.FILE_ATTRIBUTE_REPARSE_POINT
            or not directory and info.st_nlink != 1):
        raise ValueError("unsafe file")
    return info


def projects(account):
    if not ACCOUNT.fullmatch(account):
        raise ValueError
    root = Path.home()
    parts = [".claude"]
    if account != "default":
        if os.name == "nt":
            root = Path(os.environ["CAGE_CLI_ACCOUNT_ROOT"])
            parts = []
        else:
            parts = [".local", "share", "cage", "claude-accounts"]
        parts += [account, "config"]
    check(root, True)
    for part in parts + ["projects"]:
        root /= part
        check(root, True)
    return root


def locate(ref):
    project, name = ref["project"], ref["name"]
    if not component(project) or not component(name):
        raise ValueError
    folder = projects(ref["account"]) / project
    check(folder, True)
    if name.lower().endswith(".md"):
        folder /= "memory"
        check(folder, True)
    elif not SESSION.fullmatch(name):
        raise ValueError
    return folder / name


def manifest(accounts, limit=None, after=()):
    if limit is not None and not 1 <= limit <= 4096:
        raise ValueError
    after = tuple(after)
    files, skipped = [], 0
    for account in sorted(accounts):
        if (account,) < after[:1]:
            continue
        try:
            root = projects(account)
        except FileNotFoundError:
            continue
        for project in sorted(root.iterdir(), key=lambda p: p.name):
            if not component(project.name) or (account, project.name) < after[:2]:
                continue
            try:
                check(project, True)
                for kind, folder in (("0", project), ("1", project / "memory")):
                    prefix = (account, project.name, kind)
                    if prefix < after[:3]:
                        continue
                    try:
                        check(folder, True)
                    except FileNotFoundError:
                        continue
                    except ValueError:
                        # CCBox also links secondary profiles to default project memory.
                        if account == "default":
                            skipped += 1
                        continue
                    for path in sorted(folder.iterdir(), key=lambda p: p.name):
                        cursor = prefix + (path.name,)
                        if cursor <= after:
                            continue
                        if not (SESSION.fullmatch(path.name) if folder == project
                                else path.name.lower().endswith(".md")):
                            continue
                        try:
                            info = check(path, False)
                            if not component(path.name) or info.st_size > (MAX_SESSION if folder == project else CHUNK):
                                raise ValueError
                            if info.st_size:
                                files.append(dict(account=account, project=project.name, name=path.name,
                                                  size=info.st_size, stamp=info.st_mtime_ns))
                                if limit and len(files) >= limit:
                                    return dict(files=files, skipped=skipped, next=cursor)
                                if len(files) >= 4096:  # legacy host
                                    return dict(files=files, skipped=skipped+1)
                        except (OSError, ValueError):
                            skipped += 1
            except (OSError, ValueError):
                skipped += 1
    return dict(files=files, skipped=skipped)


def read_part(ref):
    path = locate(ref)
    info = check(path, False)
    offset, length = ref["offset"], ref["length"]
    if (offset < 0 or not 0 < length <= CHUNK or offset+length > info.st_size
            or (info.st_size, info.st_mtime_ns) != (ref["size"], ref["stamp"])):
        raise ValueError
    with path.open("rb") as stream:
        if not os.path.samestat(info, os.fstat(stream.fileno())):
            raise ValueError
        stream.seek(offset)
        data = stream.read(length)
        if len(data) != length or os.fstat(stream.fileno()).st_mtime_ns != info.st_mtime_ns:
            raise ValueError
    return base64.b64encode(data).decode("ascii")


def restore_note(ref, data):
    # Only publish a complete, previously missing note in an existing project.
    if not ref["name"].lower().endswith(".md") or not 0 < len(data) <= CHUNK:
        raise ValueError
    data.decode("utf-8")
    try:
        path = locate(ref)
    except FileNotFoundError:
        if not component(ref["project"]) or not component(ref["name"]):
            raise ValueError
        project = projects(ref["account"]) / ref["project"]
        check(project, True)
        (project / "memory").mkdir(mode=0o700, exist_ok=True)
        path = locate(ref)
    stream = tempfile.NamedTemporaryFile(dir=path.parent, delete=False)
    temp = Path(stream.name)
    try:
        with stream:
            stream.write(data)
            stream.flush()
            os.fsync(stream.fileno())
        try:
            os.link(temp, path)
        except FileExistsError:
            return {"exists": True}
        return {"restored": True}
    finally:
        temp.unlink(missing_ok=True)


def backup_root(namespace, create):
    # Guest storage is never a request-supplied filesystem path.
    if not re.fullmatch("[a-f0-9]{32}", namespace):
        raise ValueError
    root = Path.home()
    check(root, True)
    for part in (".local", "share", "ccbox", "memory-backups", namespace):
        root /= part
        if create:
            root.mkdir(mode=0o700, exist_ok=True)
        check(root, True)
    return root


def backup_io(req):
    op, name = req["op"], req["id"]
    if not re.fullmatch("index|[a-f0-9]{64}", name):
        raise ValueError
    try:
        root = backup_root(req["namespace"], op == "put")
    except FileNotFoundError:
        if op == "get":
            return {"missing": True}
        raise
    path = root / (name + ".bin")
    if op == "get":
        try:
            info = check(path, False)
        except FileNotFoundError:
            return {"missing": True}
        offset = req["offset"]
        if not 0 <= offset < info.st_size <= MAX_SESSION + CHUNK:
            raise ValueError
        with path.open("rb") as stream:
            if not os.path.samestat(info, os.fstat(stream.fileno())):
                raise ValueError
            stream.seek(offset)
            data = stream.read(CHUNK)
        return {"total": info.st_size, "data": base64.b64encode(data).decode("ascii")}
    if op == "remove":
        if name == "index":
            raise ValueError
        check(path, False)
        path.unlink()
        return {"ok": True}
    if op != "put" or not re.fullmatch("[a-f0-9]{64}", req["transfer"]):
        raise ValueError
    stage = root / ("." + req["transfer"] + ".part")
    offset, total = req["offset"], req["total"]
    data = base64.b64decode(req["data"], validate=True)
    if not (0 < len(data) <= CHUNK and 0 <= offset < offset+len(data) <= total <= MAX_SESSION+CHUNK):
        raise ValueError
    if offset:
        info = check(stage, False)
        if info.st_size != offset:
            raise ValueError
    with stage.open("ab" if offset else "xb") as stream:
        if offset and not os.path.samestat(info, os.fstat(stream.fileno())):
            raise ValueError
        stream.write(data)
        stream.flush()
        if offset+len(data) == total:
            os.fsync(stream.fileno())
    if offset+len(data) == total:
        os.replace(stage, path)
    return {"ok": True}


def run(request):
    os.umask(0o077)
    if request["op"] in ("get", "put", "remove"):
        return backup_io(request)
    if request["op"] == "list":
        result = manifest(request["accounts"], request.get("limit"), request.get("after", ()))
        if request.get("namespace") and not request.get("after"):
            # Report only opaque, complete objects. A missing or truncated file
            # must be re-copied even if the source timestamp is unchanged.
            objects = {}
            try:
                root = backup_root(request["namespace"], False)
                # A transfer has a 90-second budget. Keep recent partials and
                # never follow links or touch unrelated files in the archive.
                cutoff = time.time() - 24 * 3600
                for entry in root.iterdir():
                    if re.fullmatch(r"\.[a-f0-9]{64}\.part", entry.name):
                        try:
                            if check(entry, False).st_mtime < cutoff:
                                entry.unlink()
                        except (OSError, ValueError):
                            pass
                    elif len(objects) < 16000 and re.fullmatch(r"[a-f0-9]{64}\.bin", entry.name):
                        try:
                            objects[entry.stem] = check(entry, False).st_size
                        except (OSError, ValueError):
                            continue
            except FileNotFoundError:
                pass
            result["objects"] = objects
        return result
    if request["op"] == "read":
        refs = request["files"]
        if sum(ref["length"] for ref in refs) > CHUNK or len(refs) > 128:
            raise ValueError
        parts = []
        for ref in refs:
            try:
                parts.append(read_part(ref))
            except (OSError, ValueError):
                parts.append(None)
        return {"parts": parts}
    if request["op"] == "restore":
        return restore_note(request["file"], base64.b64decode(request["data"], validate=True))
    raise ValueError


if __name__ == "__main__":
    print(json.dumps(run(json.load(sys.stdin)), separators=(",", ":")))
