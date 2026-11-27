#!/usr/bin/env python3
"""Prepare the corresponding source and notices for the bundled Windows OpenSCAD."""
import argparse
import bz2
from concurrent.futures import ThreadPoolExecutor
from contextlib import contextmanager
import csv
import difflib
import gzip
import hashlib
import os
from pathlib import Path, PurePosixPath
import re
import runpy
import shutil
import subprocess
import tarfile
import tempfile
from urllib.parse import quote
from zipfile import ZipFile, ZipInfo, ZIP_DEFLATED, ZIP_STORED

HERE = Path(__file__).resolve().parent
INPUTS = HERE / "upstream/windows"
PREFIX = "OpenSCAD-2026.11.26"
RUNTIME_SHA256 = "da29c6365aaef1d81a6874691bf4f9f80c272a0f7430df94bc38f8e65b1d63c5"
# Each omitted entry is an upstream precompiled tool or sample unrelated to this build.
OMIT = {
    "lib3mfv2-v2.5.0.tar.gz": r"/AutomaticComponentToolkit/act\.[^/]+$",
    "libbs2b-3.1.0.tar.bz2": r"/win32/sndfile/libsndfile-1\.(dll|lib)$",
    "mimalloc-30b2d9d89099bee08e9f67a1ffb3e12e7ba45227.tar.gz":
        r"/bin/(?:mimalloc-redirect[^/]*\.(?:dll|lib)|minject[^/]*\.exe)$",
}


def sha256(path):
    with path.open("rb") as handle:
        return hashlib.file_digest(handle, "sha256").hexdigest()


def fetch(row, cache):
    name, digest = row["archive"], row["sha256"]
    target = cache / name
    if target.is_file() and sha256(target) == digest:
        return target
    urls = [row["url"], row["fallback"]]
    if row["destination"] == "mxe/pkg":
        for mirror in ("https://mirror.mxe.cc/pkg", "https://mxe-pkg.s3.amazonaws.com"):
            urls.extend([f"{mirror}/{quote(name)}_{digest}", f"{mirror}/{quote(name)}"])
    with tempfile.NamedTemporaryFile(dir=cache, delete=False) as handle:
        temp = Path(handle.name)
    try:
        for url in filter(None, urls):
            result = subprocess.run(["curl", "--fail", "--location", "--silent", "--retry", "1",
                                     "--connect-timeout", "10", "--max-time", "300",
                                     "--output", temp, url])
            if result.returncode == 0 and sha256(temp) == digest:
                os.replace(temp, target)
                return target
        raise RuntimeError(f"No matching upstream source downloaded for {name} ({digest})")
    finally:
        temp.unlink(missing_ok=True)


def omit_binaries(source, work):
    pattern = re.compile(OMIT[source.name])
    result = work / source.name
    with result.open("wb") as raw:
        compressor = (bz2.BZ2File(raw, "w") if result.suffix == ".bz2"
                      else gzip.GzipFile(filename="", mode="wb", fileobj=raw, mtime=0))
        with compressor, tarfile.open(source, "r|*") as original, tarfile.open(
            mode="w|", fileobj=compressor
        ) as output:
            for item in original:
                if not pattern.search(item.name):
                    output.addfile(item, original.extractfile(item) if item.isfile() else None)
    return result


@contextmanager
def read_tar(path):
    # Several GNU releases contain concatenated compression streams. The command
    # line decompressors handle them and also support lzip on Debian trixie.
    decoder = {".lz": "xz", ".xz": "xz", ".bz2": "bzip2", ".gz": "gzip", ".tgz": "gzip"}[path.suffix]
    with subprocess.Popen([decoder, "-dc", path], stdout=subprocess.PIPE) as proc:
        try:
            with tarfile.open(fileobj=proc.stdout, mode="r|", bufsize=256 * 1024) as source:
                yield source
            while proc.stdout.read(1024 * 1024):
                pass
        finally:
            proc.stdout.close()
        if proc.wait() != 0:
            raise RuntimeError(f"Unable to read {path.name}")


def notices(path):
    # Keep original wording and path. Source archives also retain individual file headers.
    result = {}
    with read_tar(path) as source:
        for member in source:
            parts = PurePosixPath(member.name).parts
            parts = parts[1:] if len(parts) > 1 else parts
            if not member.isfile() or not parts or ".." in parts or member.size > 2 * 1024 * 1024:
                continue
            name = parts[-1].lower()
            if (re.match(r"^(copying|copyright|licen[sc]e|notice|authors|patents)([_.-]|$)", name)
                or name.endswith(("-license", "-license.txt"))
                or name in {"qt_attribution.json", "ftl.txt", "ofl.txt"}
                or (len(parts) == 1 and name.startswith("readme"))
                or "LICENSES" in parts):
                data = source.extractfile(member).read()
                if data and b"\0" not in data:
                    result["/".join(parts)] = data
    return result


def checksum_patch(mxe, changes):
    patch = []
    with tarfile.open(mxe) as src:
        for name, old, new in changes:
            suffix = f"src/{name}.mk"
            member = next(item for item in src.getmembers() if item.name.endswith("/" + suffix))
            original = src.extractfile(member).read().decode()
            if original.count(old) != 1:
                raise RuntimeError(f"Unexpected MXE recipe for {name}")
            patch.extend(difflib.unified_diff(original.splitlines(True),
                                              original.replace(old, new).splitlines(True),
                                              f"a/{suffix}", f"b/{suffix}"))
    return "".join(patch).encode()


def add(archive, name, content, mode=0o644):
    info = ZipInfo(name)
    info.create_system = 3
    info.external_attr = (0o100000 | mode) << 16
    if isinstance(content, Path):
        info.compress_type = ZIP_STORED
        with content.open("rb") as inp, archive.open(info, "w") as out:
            shutil.copyfileobj(inp, out, length=1024 * 1024)
    else:
        archive.writestr(info, content, compress_type=ZIP_DEFLATED)


def package(rows, cache, work, target):
    with ThreadPoolExecutor(max_workers=6) as pool:
        sources = list(pool.map(lambda row: fetch(row, cache), rows))
    changes = []
    archive_name = f"{PREFIX}-sources-01.zip"
    outfile = work / archive_name
    hashes = []
    with ZipFile(outfile, "x") as archive, ThreadPoolExecutor(max_workers=6) as pool:
        jobs = [pool.submit(notices, source) for source in sources]
        for row, original, job in zip(rows, sources, jobs, strict=True):
            name = row["archive"]
            dest = row["destination"]
            source = omit_binaries(original, work) if name in OMIT else original
            digest = sha256(source) if name in OMIT else row["sha256"]
            if dest == "mxe/pkg" and name in OMIT:
                changes.append((name.split("-")[0], row["sha256"], digest))
            archive_path = f"mxe/pkg/{name}" if dest == "mxe/pkg" else f"repositories/{name}"
            add(archive, archive_path, source)
            hashes.append(f"{digest}  {archive_path}\n")
            for notice_path, content in sorted(job.result().items()):
                add(archive, f"notices/{name}/{notice_path}", content)
        mxe = next(source for row, source in zip(rows, sources, strict=True) if row["destination"] == "mxe")
        extra = {"mxe-source-checksums.patch": checksum_patch(mxe, changes),
                 "notices/parser-notices.txt": (INPUTS / "parser-notices.txt").read_bytes()}
        for name in ("BUILD.md", "sources.tsv", "restore.sh"):
            extra[name] = (INPUTS / name).read_bytes()
        for name, content in sorted(extra.items()):
            add(archive, name, content, 0o755 if name == "restore.sh" else 0o644)
            hashes.append(f"{hashlib.sha256(content).hexdigest()}  {name}\n")
        add(archive, "SHA256SUMS", "".join(hashes).encode())
    # Each GitHub release asset must be smaller than 2 GiB.
    if outfile.stat().st_size >= 2 * 1024**3:
        raise RuntimeError("Source set exceeds the GitHub release asset size limit")
    summary = work / f"{PREFIX}-SOURCES.txt"
    summary.write_text(
        f"OpenSCAD sources for PrintShelf (Windows x64)\n\n"
        f"The Windows executable bundles OpenSCAD snapshot 2026.11.26, commit fc4b81fc.\n"
        f"Obtain its corresponding source and dependency notices in {archive_name}\n"
        f"from this same release. Extract the ZIP and follow BUILD.md. The original\n"
        f"license and copyright notices are in notices/ and in each source archive.\n"
        f"OpenSCAD uses GPL-2.0-or-later with its CGAL exception. The snapshot\n"
        f"includes GPLv3 QScintilla and statically linked Qt, FFmpeg and other components.\n\n"
        f"SHA-256\n{RUNTIME_SHA256}  {PREFIX}-x86-64.zip (embedded runtime)\n"
        f"{sha256(outfile)}  {archive_name}\n", encoding="utf-8")
    os.replace(outfile, target / outfile.name)
    os.replace(summary, target / summary.name)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("destination", type=Path)
    cache_root = Path(os.environ.get("XDG_CACHE_HOME") or Path.home() / ".cache")
    parser.add_argument("--cache", type=Path, default=cache_root / "printshelf-build/openscad-sources")
    args = parser.parse_args()
    runtime = runpy.run_path(str(HERE / "prepare.py"))
    if runtime["DIGEST"] != RUNTIME_SHA256:
        parser.error("Update the source inventory for the new Windows runtime")
    runtime["windows"]()
    args.cache.mkdir(parents=True, exist_ok=True)
    args.destination.mkdir(parents=True, exist_ok=True)
    with (INPUTS / "sources.tsv").open() as handle:
        rows = list(csv.DictReader(handle, delimiter="\t"))
    with tempfile.TemporaryDirectory(dir=args.destination) as staging:
        package(rows, args.cache, Path(staging), args.destination)


if __name__ == "__main__":
    main()
