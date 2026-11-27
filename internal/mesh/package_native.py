"""Build a deterministic lib3mf asset archive from verified inputs."""

from pathlib import Path
from zipfile import ZipFile, ZipInfo, ZIP_DEFLATED
import os
import re
import subprocess
import sys
import tempfile


def package(platform, library, bindings_license, source):
    native = Path(__file__).with_name("native")
    files = {library.name: library.read_bytes(), "LICENSE-lib3mf-go.txt": bindings_license.read_bytes()}
    with ZipFile(source) as upstream:
        for name, member in {
            "LICENSE-lib3mf.txt": "LICENSE",
            "LICENSE-libzip.txt": "submodules/libzip/LICENSE",
            "LICENSE-zlib.txt": "submodules/zlib/LICENSE",
            "LICENSE-cpp-base64.txt": "submodules/cpp-base64/LICENSE",
            "LICENSE-fast-float-MIT.txt": "submodules/fast_float/LICENSE-MIT",
        }.items():
            files[name] = upstream.read(member)

        # The vendored translation units carry additional copyright years.
        headers = set()
        for member in upstream.namelist():
            if member.startswith("Libraries/libzip/") and member.endswith((".c", ".h")):
                headers.update(re.findall(rb"(?im)^\s*(Copyright \(C\) [^\r\n]+)", upstream.read(member)))
        files["LICENSE-libzip.txt"] += b"\n" + b"\n".join(sorted(headers)) + b"\n"
        base64_source = upstream.read("Libraries/cpp-base64/Source/base64.cpp")
        files["LICENSE-cpp-base64.txt"] += b"\n" + base64_source.split(b"*/", 1)[0] + b"*/\n"

    if platform == "windows":
        imports = subprocess.check_output(["x86_64-w64-mingw32-objdump", "-p", library], text=True)
        names = {name.lower() for name in re.findall(r"DLL Name:\s*(\S+)", imports)}
        if not names or names - {"advapi32.dll", "kernel32.dll", "msvcrt.dll", "ole32.dll"}:
            raise SystemExit(f"Unexpected lib3mf import table: {sorted(names)}")
        for name, path in {
            "LICENSE-MinGW-w64.txt": "/usr/share/doc/mingw-w64-x86-64-dev/copyright",
            "LICENSE-GCC-Runtime.txt": "/usr/share/doc/gcc-mingw-w64-x86-64-posix-runtime/copyright",
            "COPYING-GPL-3.txt": "/usr/share/common-licenses/GPL-3",
        }.items():
            files[name] = Path(path).read_bytes()

    # A failed or concurrent build must leave a complete archive available.
    with tempfile.NamedTemporaryFile(dir=native, delete=False) as tmp:
        staging = Path(tmp.name)
    try:
        with ZipFile(staging, "w") as dest:
            for name, data in sorted(files.items()):
                dest.writestr(ZipInfo(name), data, compress_type=ZIP_DEFLATED, compresslevel=9)
        os.replace(staging, native / f"{platform}.zip")
    finally:
        staging.unlink(missing_ok=True)


if __name__ == "__main__":
    package(sys.argv[1], *map(Path, sys.argv[2:]))
