"""Runs only inside the guest's temporary CCBox maintenance service."""
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
from urllib.parse import unquote

WORK = Path(__file__).parent
ROOT = Path("/var/lib/ccbox-clients")
STATUS = Path("/var/lib/dpkg/status")
SOURCES = (Path("/etc/apt"), Path("/usr/share/keyrings"), Path("/etc/dpkg"))
ENV = {"PATH": "/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL": "C", "TZ": "UTC",
       "DEBIAN_FRONTEND": "noninteractive", "APT_CONFIG": str(WORK / "apt.conf")}
REPOS = {
    # xAI publishes Grok Build under the Debian package name cursor.
    "grok": ("cursor", "stable", "https://downloads.cursor.com/aptrepo",
             "https://downloads.cursor.com/keys/anysphere.asc", "asc",
             "9d2adcc95efdf65e6e76f964968734551ab70181634781f9d5952b271895ec03"),
    "codex": ("chatgpt", "stable", "https://persistent.oaistatic.com/codex-app-prod/linux/deb",
              "https://persistent.oaistatic.com/codex-app-prod/linux/repository-signing-key.gpg", "gpg",
              "e8851412e552bdda220e0c88bbb3e6e2af46d4240b40ed0230cf167e7a60499c"),
    "antigravity": ("antigravity-app", "antigravity-app-debian",
                    "https://us-central1-apt.pkg.dev/projects/antigravity-auto-updater-dev",
                    "https://us-central1-apt.pkg.dev/doc/repo-signing-key.gpg", "asc",
                    "3ecc63922b7795eb23fdc449ff9396f9114cb3cf186d6f5b53ad4cc3ebfbb11f"),
}
DEPS = ("dbus-x11 dbus-daemon xauth x11-utils x11-xserver-utils tigervnc-standalone-server "
        "tigervnc-tools openbox gnome-keyring gcr socat libglib2.0-bin xdg-utils libsecret-1-0 git").split()
VERSION = r"[0-9][0-9A-Za-z.+:~_-]{0,95}"


class Failure(Exception):
    pass


def require(ok, code):
    if not ok:
        raise Failure(code)


def run(*args, code="CONFLICT", allowed=(0,), proxy_url=None):
    env = ENV.copy()
    if proxy_url:
        env.update(http_proxy=proxy_url, https_proxy=proxy_url)
    p = subprocess.run(args, env=env, stdin=subprocess.DEVNULL, capture_output=True, umask=0o022)
    require(p.returncode in allowed, code)
    return p.stdout.decode("utf-8", "replace").strip()


def digest(path):
    # Python 3.9 and 3.10 do not provide hashlib.file_digest.
    checksum = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1024 * 1024), b""):
            checksum.update(chunk)
    return checksum.hexdigest()


def sources():
    files = {}
    for root in SOURCES:
        for path in sorted(root.rglob("*")):
            if path.is_symlink():
                files[str(path)] = [os.readlink(path), digest(path) if path.is_file() else None]
            elif path.is_file():
                files[str(path)] = digest(path)
                if root.name == "dpkg" and re.search(rb"(?m)^\s*(pre|post)-invoke\b", path.read_bytes()):
                    raise Failure("SOURCE_CHANGED")
    return files


def save(path, value):
    f = tempfile.NamedTemporaryFile(mode="w", dir=path.parent, prefix=path.name + ".", delete=False)
    try:
        with f:
            f.write(value)
            if path.parent == ROOT:
                os.fchmod(f.fileno(), 0o644)
            f.flush()
            os.fsync(f.fileno())
        os.replace(f.name, path)
    finally:
        Path(f.name).unlink(missing_ok=True)
    sync_directory(path.parent)


def sync_directory(directory):
    fd = os.open(directory, os.O_DIRECTORY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def identity(pkg):
    record = Path("/var/lib/dpkg/info") / (pkg + ".list")
    require(record.is_file() and not record.is_symlink() and record.stat().st_uid == 0, "STATE")
    value = run("stat", "-c", "%i:%z", str(record), code="STATE")
    require(value, "STATE")
    return value


def owned(path, version, pkg):
    return (path.is_file() and not path.is_symlink() and path.stat().st_uid == 0
            and not path.stat().st_mode & 0o022 and path.read_text().rstrip("\n") == version + "\n" + identity(pkg))


def state(pkg):
    answer = run("dpkg-query", "-W", r"--showformat=${Status}\t${Version}", pkg,
                 allowed=(0, 1), code="STATE")
    if not answer or answer.startswith(("deinstall ok config-files", "unknown ok not-installed")):
        return "-", ""
    status, version = answer.split("\t")
    return version, status


def stopped(provider):
    state = run("systemctl", "show", "ccbox-ai-" + provider + ".service", "--value",
                "-p", "ActiveState", allowed=(0, 4), code="STATE")
    require(state in ("inactive", "failed"), "STATE")


def check_grok_paths(previous):
    # Its maintainer scripts replace both links even if not owned by dpkg.
    for name in ("cursor", "grok-build"):
        path = Path("/usr/bin") / name
        if path.is_symlink() or path.exists():
            require(previous != "-" and path.is_symlink() and
                    os.readlink(path) == "/usr/share/cursor/bin/" + name, "CONFLICT")
    if previous == "-":
        for name in ("/usr/share/cursor", "/usr/share/applications/cursor.desktop",
                     "/usr/share/applications/cursor-url-handler.desktop"):
            path = Path(name)
            require(not path.exists() and not path.is_symlink(), "CONFLICT")


def installed(provider, previous):
    stopped(provider)
    pkg = REPOS[provider][0]
    version, status = state(pkg)
    require(version == previous, "STATE")
    if provider == "grok":
        check_grok_paths(previous)
    if version == "-":
        return False
    require(re.fullmatch(VERSION, version), "STATE")
    interrupted = ROOT / (provider + ".interrupted")
    if interrupted.exists() or interrupted.is_symlink():
        require((owned(interrupted, version, pkg) or owned(ROOT / provider, version, pkg)) and status in (
            "install ok installed", "install ok unpacked", "install ok half-configured",
            "install reinstreq half-installed"), "STATE")
        return True
    require(status == "install ok installed" and owned(ROOT / provider, version, pkg), "STATE")
    return False


def prerequisite():
    for path in ("/usr/bin/chromium", "/usr/local/bin/cage-input-session"):
        require(os.access(path, os.X_OK), "PREREQUISITE")


def configure(provider, arch, offline, proxy_url):
    for sub in ("lists", "archives", "empty"):
        (WORK / sub).mkdir(mode=0o755)
        (WORK / sub).chmod(0o755)
    WORK.chmod(0o755)
    require(re.fullmatch(r"http://cage-install:[0-9a-f]{64}@127\.0\.0\.1:18961", proxy_url), "AUTH")
    # APT_CONFIG is parsed before the normal fragments and main file. Hide
    # both there, before apt-get can register system hooks/proxy overrides.
    (WORK / "apt.conf").write_text(f'''
Dir::Etc::parts "{WORK}/empty";
Dir::Etc::main "/dev/null";
Dir::Etc::sourcelist "{WORK}/sources.list";
Dir::Etc::sourceparts "{WORK}/empty";
Dir::Etc::preferences "{WORK}/preferences";
Dir::Etc::preferencesparts "{WORK}/empty";
Dir::Etc::netrc "/dev/null";
Dir::Etc::netrcparts "{WORK}/empty";
Dir::Etc::trusted "/dev/null";
Dir::Etc::trustedparts "{WORK}/empty";
Dir::State::lists "{WORK}/lists";
Dir::Cache::archives "{WORK}/archives";
Dir::Cache::pkgcache "";
Dir::Cache::srcpkgcache "";
Acquire::Languages "none";
Acquire::http::Proxy "{proxy_url}";
Acquire::https::Proxy "{proxy_url}";
Acquire::http::Timeout "15";
Acquire::https::Timeout "15";
Acquire::https::AllowRedirect "false";
Acquire::http::AllowRedirect "false";
Acquire::AllowInsecureRepositories "false";
APT::Get::AllowUnauthenticated "false";
APT::Update::Error-Mode "any";
DPkg::Lock::Timeout "10";
PackageManager::Configure "all";
DPkg::ConfigurePending "false";
''')
    (WORK / "preferences").touch()
    (WORK / "sources.list").touch()
    if offline:
        return
    pkg, suite, repo, url, ext, pin = REPOS[provider]
    key = WORK / ("key." + ext)
    run("curl", "-q", "--proto", "=https", "-fsS", "--max-time", "60", url,
        "-o", str(key), code="SOURCE", proxy_url=proxy_url)
    require(digest(key) == pin, "SIGNATURE")
    key.chmod(0o644)
    origin = repo.split("/")[2]
    (WORK / "sources.list").write_text(
        f"deb [arch={arch} signed-by={key}] {repo} {suite} main\n"
        "deb [signed-by=/usr/share/keyrings/debian-archive-keyring.gpg] https://deb.debian.org/debian trixie main\n"
        "deb [signed-by=/usr/share/keyrings/debian-archive-keyring.gpg] https://deb.debian.org/debian-security trixie-security main\n")
    (WORK / "preferences").write_text(
        f'Package: {pkg}\nPin: origin "{origin}"\nPin-Priority: 990\n\n'
        f'Package: *\nPin: origin "{origin}"\nPin-Priority: -1\n')
    run("apt-get", "update", code="SIGNATURE")


def metadata(*specs):
    records = run("apt-cache", "show", "--no-all-versions", *specs, code="SIGNATURE")
    for record in records.split("\n\n"):
        fields = dict(re.findall(r"^([\w-]+): ([^\n]+)", record, re.M))
        if "Filename" in fields:
            yield fields


def packages(pkg, arch, repo, simulation, uris):
    versions = {}
    for line in simulation.splitlines():
        if line.startswith("Inst "):
            match = re.match(r"Inst ([a-z0-9][a-z0-9+.-]*)(?::" + arch +
                             r")? (?:\[([^]]+)\] )?\((" + VERSION + r") ", line)
            require(match, "CONFLICT")
            name, old, version = match.groups()
            require(name not in versions and (not old or name == pkg), "CONFLICT")
            versions[name] = version
        elif line.startswith(("Remv ", "Purg ")):
            raise Failure("CONFLICT")
    require(pkg in versions, "CONFLICT")
    for line in simulation.splitlines():
        if line.startswith("Conf "):
            require(line.split()[1].split(":")[0] in versions, "CONFLICT")
    manifest = {}
    for item in metadata(*(k + "=" + v for k, v in versions.items())):
        name = item["Package"]
        require(name not in manifest and versions.get(name) == item["Version"]
                and item["Architecture"] in ([arch] if name == pkg else [arch, "all"])
                and re.fullmatch("[0-9a-f]{64}", item["SHA256"]), "SIGNATURE")
        manifest[name] = {"version": item["Version"], "sha": item["SHA256"],
                          "size": int(item["Size"]), "installed": int(item["Installed-Size"])}
    require(versions.keys() == manifest.keys(), "SIGNATURE")
    for line in uris.splitlines():
        if not line.startswith("'"):
            continue
        url, filename, size, *_ = line.split()
        name = filename.split("_")[0]
        origins = ((repo + "/",) if name == pkg else
                   ("https://deb.debian.org/debian/", "https://deb.debian.org/debian-security/"))
        require(name in manifest and "url" not in manifest[name] and url.strip("'").startswith(origins)
                and ".." not in unquote(url).split("/") and int(size) == manifest[name]["size"], "SIGNATURE")
        manifest[name]["url"] = url
    require(all("url" in item for item in manifest.values()), "SIGNATURE")
    return manifest


def space(download, installed, host_free):
    total = download + installed * 1024 + (512 << 20)
    require(host_free >= total, "HOST_SPACE")
    for path in ("/", "/usr", "/var", WORK):
        require(shutil.disk_usage(path).free >= total, "SPACE")


def verify_actions(stream, plan):
    # APT invokes protocol v2 with its package manager lock held. Validate
    # actual archives and actions, not just a second solver simulation.
    header, sep, actions = stream.partition("\n\n")
    require(sep and header.startswith("VERSION 2\n"), "DRIFT")
    pkg = REPOS[plan["provider"]][0]
    manifest = plan["packages"]
    unpack, removed = set(), set()
    for line in actions.splitlines():
        name, old, _, version, action = line.split(maxsplit=4)
        if action == "**REMOVE**":
            require(plan["remove"] and name == pkg and old == plan["previous"]
                    and version == "-" and not removed, "DRIFT")
            removed.add(name)
            continue
        require(not plan["remove"] and name in manifest and manifest[name]["version"] == version, "DRIFT")
        if action == "**CONFIGURE**":
            continue
        require(name not in unpack and old == (plan["previous"] if name == pkg else "-"), "DRIFT")
        archive = Path(action)
        require(archive.parent == WORK / "archives" and not archive.is_symlink()
                and archive.is_file() and digest(archive) == manifest[name]["sha"], "DRIFT")
        unpack.add(name)
    if plan["remove"]:
        require(removed == {pkg}, "DRIFT")
    else:
        # Some versions omit implicit configure operations from the hook.
        # Explicit ones above are always constrained to the approved manifest.
        require(unpack == manifest.keys(), "DRIFT")


def check_pending(pkg, pending):
    # Do not let an install finish another transaction's pending operations.
    for record in STATUS.read_text().split("\n\n"):
        name = re.search(r"^Package: (\S+)", record, re.M)
        status = re.search(r"^Status: (\S+) (\S+) (\S+)", record, re.M)
        if not status or (pending and name and name[1] == pkg):
            continue
        require(status[2] == "ok" and status[3] in ("installed", "config-files", "not-installed")
                and not (status[3] == "installed" and status[1] in ("deinstall", "purge")), "CONFLICT")


def approve(plan, stream):
    verify_actions(stream, plan)
    provider = plan["provider"]
    require(digest(STATUS) == plan["status"] and sources() == plan["sources"], "DRIFT")
    require(installed(provider, plan["previous"]) == plan["pending"], "DRIFT")
    if not plan["remove"]:
        prerequisite()
    response = run("curl", "-q", "-fsSI", "--max-time", "6", "--noproxy", "",
                   "-o", "/dev/null", "-w", "%{http_code}", "http://ccbox.invalid/commit",
                   proxy_url=plan["proxy"], code="AUTH")
    require(response == "204", "AUTH")
    if not plan["remove"]:
        # Never promote this intent on restart. Only a fresh, verified
        # transaction can publish a final managed marker.
        if not plan["pending"]:
            save(ROOT / (provider + ".interrupted"), "unconfirmed\n")
    save(WORK / "authorized", plan["transaction"])


def bind_result(plan):
    # Still inside apt's transaction. A later same-version reinstall replaces
    # dpkg's package list, so its marker can no longer prove ownership.
    if plan["remove"] or not (WORK / "authorized").exists():
        return
    provider = plan["provider"]
    pkg = REPOS[provider][0]
    version, status = state(pkg)
    if version == plan["packages"][pkg]["version"] and status in (
            "install ok installed", "install ok unpacked", "install ok half-configured"):
        save(ROOT / (provider + ".interrupted"), version + "\n" + identity(pkg) + "\n")


def commit(plan, args):
    if plan["provider"] == "grok":
        # Disable the package's optional global apt source even when noninteractive.
        require(Path("/usr/share/debconf/confmodule").is_file(), "PREREQUISITE")
        override = WORK / "debconf.dat"
        override.write_text("Name: cursor/add-cursor-repo\nTemplate: cursor/add-cursor-repo\n"
                            "Value: false\nOwners: cursor\nFlags: seen\n\n")
        ENV["DEBCONF_DB_OVERRIDE"] = "File{Filename:" + str(override) + " Readonly:true}"
    hook = WORK / "verify"
    hook.write_text(f"#!/bin/sh\nexec /usr/bin/python3 -I {WORK}/maintain.py verify\n")
    hook.chmod(0o700)
    save(WORK / "approved.json", json.dumps(plan))
    with (WORK / "apt.conf").open("a") as f:
        f.write(f'DPkg::Pre-Install-Pkgs:: "{hook}";\nDPkg::Tools::Options::{hook}::Version "2";\n')
        f.write(f'DPkg::Post-Invoke:: "/usr/bin/python3 -I {WORK}/maintain.py bind";\n')
    try:
        run("apt-get", "-y", "--no-download", *args, code="COMMIT")
    except Failure:
        if (WORK / "failure").exists():
            raise Failure((WORK / "failure").read_text())
        raise
    finally:
        require(plan["sources"] == sources(), "SOURCE_CHANGED")
    require((WORK / "authorized").read_text() == plan["transaction"], "COMMIT")


def maintain(provider, action, previous, expected, host_free, proxy_url):
    pkg, _, repo, _, _, pin = REPOS[provider]
    arch = run("dpkg", "--print-architecture", code="PREREQUISITE")
    require(arch in ("amd64", "arm64") and
            Path("/etc/debian_version").read_text().strip().split(".")[0] == "13", "PREREQUISITE")
    require(not ROOT.is_symlink() and (not ROOT.exists() or
            (ROOT.stat().st_uid == 0 and not ROOT.stat().st_mode & 0o022)), "STATE")
    pending = installed(provider, previous)
    remove = action in ("check-remove", "remove")
    baseline = sources()
    status = digest(STATUS)
    check_pending(pkg, pending)
    if remove:
        require(previous != "-" and not pending, "STATE")
    else:
        prerequisite()
        space(0, 0, host_free)
    configure(provider, arch, remove, proxy_url)
    if remove:
        args = ["remove", pkg]
        simulation = run("apt-get", "-s", *args)
        actions = [line.split()[:2] for line in simulation.splitlines()
                   if line.startswith(("Inst ", "Remv ", "Purg ", "Conf "))]
        require(actions == [["Remv", pkg]], "CONFLICT")
        manifest = {}
        version = previous
        required = "remove"
    else:
        candidate = next(metadata(pkg + ":" + arch), None)
        require(candidate and candidate["Package"] == pkg and candidate["Architecture"] == arch
                and re.fullmatch(VERSION, candidate["Version"]), "SIGNATURE")
        version = candidate["Version"]
        required = "install"
        if previous != "-":
            run("dpkg", "--compare-versions", version, "ge", previous)
            required = "repair" if version == previous else "update"
        args = ["--no-install-recommends", "--no-remove", "--reinstall", "install", pkg + ":" + arch + "=" + version]
        for dep in DEPS:
            if state(dep)[1] not in ("install ok installed", "hold ok installed"):
                args.append(dep)
        simulation = run("apt-get", "-s", *args)
        uris = run("apt-get", "--print-uris", "-y", "--download-only", *args)
        manifest = packages(pkg, arch, repo, simulation, uris)
        require(manifest[pkg]["version"] == version, "DRIFT")
        size = sum(item["size"] for item in manifest.values())
        installed_kib = sum(item["installed"] for item in manifest.values())
        space(size, installed_kib, host_free)
    machine = Path("/etc/machine-id").read_text().strip()
    require(machine and status == digest(STATUS) and baseline == sources(), "DRIFT")
    plan = dict(provider=provider, previous=previous, pending=pending, remove=remove,
                packages=manifest, status=status, sources=baseline, machine=machine, arch=arch,
                pin=pin, args=args, simulation=simulation)
    tx = hashlib.sha256(json.dumps(plan, sort_keys=True).encode()).hexdigest()
    if action == "check-remove":
        return f"REMOVE {tx} {previous}"
    if action == "check":
        return f"PLAN {tx} {version} {size} {installed_kib} {len(manifest)} {str(required == 'update').lower()}"
    require(action == required and tx == expected, "DRIFT")
    if not remove:
        run("apt-get", "--download-only", "-y", *args, code="SOURCE")
        # Recheck after downloads consumed temporary storage.
        space(0, installed_kib, host_free)
    ROOT.mkdir(mode=0o755, exist_ok=True)
    ROOT.chmod(0o755)
    plan.update(proxy=proxy_url, transaction=tx)
    commit(plan, args)
    marker = ROOT / provider
    intent = ROOT / (provider + ".interrupted")
    if remove:
        require(state(pkg)[0] == "-", "COMMIT")
        marker.unlink()
    else:
        require(state(pkg) == (version, "install ok installed"), "COMMIT")
        prerequisite()
        for tool in ("xauth", "xdpyinfo", "xprop", "xrandr", "Xtigervnc", "tigervncpasswd",
                     "dbus-run-session", "gnome-keyring-daemon", "gdbus", "xdg-mime", "openbox", "socat"):
            require(shutil.which(tool, path=ENV["PATH"]), "PREREQUISITE")
        binary = Path("/usr/bin") / pkg
        if provider == "grok":
            binary = Path("/usr/share/cursor/cursor")
            require("Name=Grok Build" in Path("/usr/share/applications/cursor.desktop").read_text().splitlines(), "COMMIT")
        files = run("dpkg-query", "-L", pkg, code="COMMIT").splitlines()
        require(os.access(binary, os.X_OK) and (str(binary) in files or str(binary.resolve()) in files), "COMMIT")
        require(owned(intent, version, pkg), "STATE")
        os.replace(intent, marker)
    return "DONE"


if __name__ == "__main__":
    verify = sys.argv[1:] == ["verify"]
    try:
        if sys.argv[1:] == ["bind"]:
            bind_result(json.loads((WORK / "approved.json").read_text()))
        elif verify:
            approve(json.loads((WORK / "approved.json").read_text()), sys.stdin.read())
        else:
            print(maintain(*sys.argv[1:5], int(sys.argv[5]), proxy))
    except Exception as error:
        code = str(error) if isinstance(error, Failure) else ("DRIFT" if verify else "COMMIT")
        if verify:
            (WORK / "failure").write_text(code)
        else:
            print("ERROR", code)
        sys.exit(1)
