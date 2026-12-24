"""Use only the trusted candidate from the guest's freshly updated APT cache."""
import hashlib
import os
from pathlib import Path


def seed(apt, apt_pkg, source):
    cache = apt.Cache()
    archives = Path(apt_pkg.config.find_dir("Dir::Cache::archives"))
    with apt_pkg.FileLock(str(archives / "lock")):
        for item in source.glob("*.deb"):
            try:
                if item.is_symlink() or not item.is_file() or item.stem not in cache:
                    continue
                package = cache[item.stem]
                candidate = package.candidate
                if not candidate or (package.is_installed and not package.is_upgradable):
                    continue
                if not any(o.trusted and o.origin == "Debian" for o in candidate.origins):
                    continue
                if candidate.size != item.stat().st_size or not candidate.sha256:
                    continue
                with item.open("rb") as data:
                    if hashlib.file_digest(data, "sha256").hexdigest() != candidate.sha256:
                        continue
                version = candidate.version.replace(":", "%3a")
                filename = f"{item.stem}_{version}_{candidate.architecture}.deb"
                if Path(filename).name != filename or (archives / filename).exists():
                    continue
                os.replace(item, archives / filename)
            finally:
                item.unlink(missing_ok=True)


if __name__ == "__main__":
    import apt
    import apt_pkg

    seed(apt, apt_pkg, Path("/var/cache/ccbox-lite"))
