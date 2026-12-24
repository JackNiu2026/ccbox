"""Keep upstream test programs and debug images out of the signed app."""
import gzip
import hashlib
import io
import tarfile


# Only these non-runtime artifacts in the SHA-256 pinned source snapshots
# have been reviewed. Never remove arbitrary files based on their extension.
PREBUILT = {
    "OpenCorePkg-1.0.8-source.tar.gz": {
        "OpenCorePkg-1.0.8/Debug/GdbSyms/Bin/Ia32_XCODE5/GdbSyms.dll",
        "OpenCorePkg-1.0.8/Debug/GdbSyms/Bin/X64_XCODE5/GdbSyms.dll",
        "OpenCorePkg-1.0.8/Utilities/CreateVault/RsaTool",
        "OpenCorePkg-1.0.8/Utilities/LogoutHook/Legacy/nvramdump",
        "OpenCorePkg-1.0.8/Utilities/TestMacho/kernel",
    },
    "VirtualSMC-1.3.8-source.tar.gz": {"VirtualSMC-1.3.8/Tools/smcread/libSMC.dylib"},
}


def is_macho(header):
    return header[:4].hex() in {
        "cefaedfe", "cffaedfe", "feedface", "feedfacf",
        "cafebabe", "cafebabf", "bebafeca", "bfbafeca",
    }


def copy_sources(source, destination):
    expected = PREBUILT[source.name]
    excluded = set()
    # Stream between archives. Never extract upstream paths to disk.
    with tarfile.open(source, "r:gz") as original, destination.open("xb") as out, \
            gzip.GzipFile(filename="", fileobj=out, mode="wb", mtime=0) as compressed, \
            tarfile.open(fileobj=compressed, mode="w|") as result:
        for item in original:
            if item.isdir():
                result.addfile(item)
                continue
            if not item.isfile():
                raise RuntimeError("Unexpected source member: " + item.name)
            with original.extractfile(item) as stream:
                if is_macho(stream.read(4)):
                    if item.name not in expected or item.name in excluded:
                        raise RuntimeError("Review unexpected Mach-O in source: " + item.name)
                    excluded.add(item.name)
                    continue
                stream.seek(0)
                result.addfile(item, stream)
    if excluded != expected:
        raise RuntimeError("Upstream prebuilt files changed: " + source.name)
    return sorted(excluded)


def verify_sources(archive, prefix, records):
    """Recheck the actual signing ZIP, including when packaging a legacy DMG."""
    for name, expected in PREBUILT.items():
        data = archive.read(prefix + "licenses/sources/" + name)
        with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as tar:
            for item in tar:
                if item.isfile() and is_macho(tar.extractfile(item).read(4)):
                    raise RuntimeError("Mach-O in signing input: " + item.name)
        record, = [r for r in records if r["name"] == name]
        if (record.get("excluded_prebuilt") != sorted(expected)
                or record["sha256"] != hashlib.sha256(data).hexdigest()
                or record["sha256"] == record["upstream_sha256"]):
            raise RuntimeError("Source provenance mismatch: " + name)
