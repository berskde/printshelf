#!/usr/bin/env python3
"""Verify vendored generator inputs and fetch the pinned Windows runtime."""
import argparse
import hashlib
from pathlib import Path
import os
import subprocess
import tempfile
import urllib.request

HERE = Path(__file__).resolve().parent
ASSETS = HERE / "assets"
ARCHIVE = HERE / "native/openscad.zip"
URL = "https://files.openscad.org/snapshots/OpenSCAD-2026.11.26-x86-64.zip"
DIGEST = "da29c6365aaef1d81a6874691bf4f9f80c272a0f7430df94bc38f8e65b1d63c5"


def digest(path):
    with path.open("rb") as handle:
        return hashlib.file_digest(handle, "sha256").hexdigest()


def windows():
    if ARCHIVE.exists() and digest(ARCHIVE) == DIGEST:
        return
    with tempfile.NamedTemporaryFile(dir=ARCHIVE.parent, delete=False) as tmp:
        try:
            with urllib.request.urlopen(URL, timeout=90) as response:
                while block := response.read(1024 * 1024):
                    tmp.write(block)
            tmp.close()
            if digest(Path(tmp.name)) != DIGEST:
                raise ValueError("OpenSCAD archive SHA-256 checksum mismatch")
            os.replace(tmp.name, ARCHIVE)
        finally:
            Path(tmp.name).unlink(missing_ok=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--windows", action="store_true")
    parser.add_argument("--regenerate-paths", action="store_true")
    args = parser.parse_args()
    if args.regenerate_paths or not (ASSETS / "paths/puzzle.scad").exists():
        (ASSETS / "paths").mkdir(exist_ok=True)
        project = HERE / "upstream"
        subprocess.run(["uv", "run", "--isolated", "--frozen", "--project", str(project),
                        str(project / "extract_paths.py"), "puzzle.svg", "paths/puzzle.scad"],
                       cwd=ASSETS, check=True)
    for line in (HERE / "assets.sha256").read_text().splitlines():
        expected, path = line.split("  ", 1)
        if digest(ASSETS / path) != expected:
            raise ValueError(f"GridFlock resource checksum mismatch: {path}")
    if args.windows:
        windows()


if __name__ == "__main__":
    main()
