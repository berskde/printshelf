"""Make the pinned lib3mf source kit used by the desktop release builds."""

from pathlib import Path
import sys
from zipfile import ZipFile, ZipInfo


def build_sources(original, output):
    with ZipFile(original) as upstream, ZipFile(output, "w") as result:
        for name in sorted(upstream.namelist()):
            # Upstream packages ACT for seven hosts and includes Verpatch for
            # updating its Windows resources. The generator's Go source and the
            # generated C++ consumed by lib3mf are included.
            if name.startswith(("AutomaticComponentToolkit/act.", "submodules/AutomaticComponentToolkit/act.")):
                continue
            if name == "submodules/AutomaticComponentToolkit/Build/verpatch.exe":
                continue
            # The desktop configuration uses zlib and libzip. The unused
            # LibreSSL tree includes sample private keys. Encrypted and
            # malformed ZIPs, model fixtures and compiled help belong to tests
            # and examples outside the build.
            if name.startswith(("Libraries/libressl/", "Tests/TestFiles/")):
                continue
            if name.lower().endswith((".zip", ".3mf", ".stl", ".chm", ".pk")):
                continue
            info = upstream.getinfo(name)
            if info.is_dir():
                continue
            member = ZipInfo(name)
            member.external_attr = info.external_attr
            # Stored entries make this archive's digest independent of zlib.
            result.writestr(member, upstream.read(info))


if __name__ == "__main__":
    build_sources(*map(Path, sys.argv[1:]))
