#!/usr/bin/env bash
# Stage one Git revision and its corresponding sources for a GitHub release.
set -euo pipefail

root=$(git rev-parse --show-toplevel)
cd "$root"
revision=$(git rev-parse --verify HEAD)
short=${revision:0:12}
source_name="PrintShelf-$short"
native_sources=lib3mf-2.5.0-build-source.zip
scad_sources=OpenSCAD-2026.11.26
upload="$root/dist/upload"
destination="$upload/$short"
assets=(BUILD.txt LICENSE.txt "$scad_sources-SOURCES.txt" "$scad_sources-sources-01.zip"
        "$source_name-source.tar.gz" PrintShelf.exe SOURCES.md THIRD-PARTY-NOTICES.txt
        "$native_sources" printshelf)

verify_files() {
    python3 - "$@" <<'PY'
import sys
from pathlib import Path

folder = Path(sys.argv[1])
expected = set(sys.argv[2:])
actual = {path.name for path in folder.iterdir()}
if actual != expected:
    raise SystemExit(f"Release file list differs: missing={expected - actual}, extra={actual - expected}")
for name in expected:
    file = folder / name
    if file.is_symlink() or not file.is_file() or not 0 < file.stat().st_size < 2**31:
        raise SystemExit(f"Invalid GitHub release asset: {name}")
PY
}

if [[ -d $destination ]]; then
    (
        cd "$destination"
        verify_files . "${assets[@]}" SHA256SUMS
        grep -Fxq "PrintShelf commit $revision" BUILD.txt
        sha256sum -- "${assets[@]}" | cmp - SHA256SUMS
    )
    echo "$destination"
    exit 0
fi

mkdir -p "$upload"
work=$(mktemp -d)
stage=$(mktemp -d "$upload/.stage.XXXXXXXX")
trap 'rm -rf -- "$work" "$stage"' EXIT
git archive --format=tar --prefix="$source_name/" "$revision" |
    gzip -n > "$stage/$source_name-source.tar.gz"
tar -xzf "$stage/$source_name-source.tar.gz" -C "$work"
cd "$work/$source_name"

# The task checks the snapshot's pinned checksum before using this cache.
scad=internal/gridflock/native/openscad.zip
if [[ -f $root/$scad ]]; then
    cp "$root/$scad" "$scad"
fi
just linux
just test
just windows
python3 internal/gridflock/windows_sources.py "$stage"

native_cache=${XDG_CACHE_HOME:-"$HOME/.cache"}/printshelf-build
cp "${PRINTSHELF_LIB3MF_SOURCE:-$native_cache/$native_sources}" "$stage/$native_sources"
(cd "$stage" && echo "c14758b7730433b5e5b59c11c0242af1ac5a4529601a8f8951dfb28a51895553  $native_sources" | sha256sum --check)
cp dist/windows-x64/PrintShelf.exe dist/linux-amd64/printshelf "$stage/"
cp LICENSE "$stage/LICENSE.txt"
cp frontend/public/LICENSES.txt "$stage/THIRD-PARTY-NOTICES.txt"
cp docs/release-sources.md "$stage/SOURCES.md"
go_version=$(go env GOVERSION)
{
    echo "PrintShelf commit $revision"
    echo "Go runtime source: https://go.dev/dl/$go_version.src.tar.gz"
    go version
    node --version
    npm --version
    dpkg-query -W mingw-w64-x86-64-dev gcc-mingw-w64-x86-64-posix-runtime
} > "$stage/BUILD.txt"

# Check the exact native archives embedded by Go before publishing their sources.
cd "$stage"
python3 - "$work/$source_name" <<'PY'
import mmap
from pathlib import Path
import sys
from zipfile import ZipFile

source = Path(sys.argv[1])
for target, binary in [("linux", "printshelf"), ("windows", "PrintShelf.exe")]:
    native = source / f"internal/mesh/native/{target}.zip"
    with ZipFile(native) as z:
        dlls = {name.lower() for name in z.namelist() if name.lower().endswith(".dll")}
        if dlls != ({"lib3mf.dll"} if target == "windows" else set()):
            raise SystemExit(f"Unexpected DLLs in {target} lib3mf archive: {dlls}")
    embedded = [native, source / "frontend/public/LICENSES.txt"]
    if target == "windows":
        embedded.append(source / "internal/gridflock/native/openscad.zip")
    with open(binary, "rb") as handle, mmap.mmap(handle.fileno(), 0, access=mmap.ACCESS_READ) as image:
        for item in embedded:
            if image.find(item.read_bytes()) < 0:
                raise SystemExit(f"{binary} does not contain the expected {item.name}")

PY
verify_files . "${assets[@]}"
sha256sum -- "${assets[@]}" > "$work/SHA256SUMS"
mv "$work/SHA256SUMS" .
(cd "$upload" && mv -T -- "$stage" "$destination")
echo "$destination"
