#!/usr/bin/env bash
# Assemble lib3mf for //go:embed. Run inside the Linux amd64 devcontainer.
if [ -z "${BASH_VERSION:-}" ]; then exec bash "$0" "$@"; fi
set -euo pipefail
target=${1:-all}
case "$target" in
    all) bash "$0" linux; exec bash "$0" windows ;;
    linux|windows) ;;
    *) echo "Usage: $0 [linux|windows|all]" >&2; exit 2 ;;
esac
cd "$(dirname "$0")/../.."
module=github.com/3MFConsortium/lib3mf.go/v2
version=2.5.0
if [[ $(go list -m -f '{{.Version}}' "$module") != "v$version" ]]; then
    echo "lib3mf bindings and native source versions differ" >&2
    exit 1
fi
go mod download "$module"
bindings=$(go list -m -f '{{.Dir}}' "$module")

# Keep downloads outside the repository. A release source bundle can also
# supply this exact archive, including the licenses for statically linked code.
source_name=lib3mf-2.5.0-source-with-submodules.zip
upstream_sha=46914f7c7a82ee0839fdd09b339daf621540d5c8d8904b2a0449fd67353dd7cb
source_sha=c14758b7730433b5e5b59c11c0242af1ac5a4529601a8f8951dfb28a51895553
cache=${XDG_CACHE_HOME:-"$HOME/.cache"}/printshelf-build
mkdir -p "$cache" internal/mesh/native
work=$(mktemp -d "$cache/.lib3mf-build.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
source_zip="$cache/lib3mf-2.5.0-build-source.zip"
verified() { [[ -f "$1" ]] && [[ $(sha256sum < "$1") == "$2  -" ]]; }
if [[ -n ${PRINTSHELF_LIB3MF_SOURCE:-} ]]; then
    source_zip=$PRINTSHELF_LIB3MF_SOURCE
    if ! verified "$source_zip" "$source_sha"; then
        echo "Invalid lib3mf build source ZIP: $source_zip" >&2
        exit 1
    fi
elif ! verified "$source_zip" "$source_sha"; then
    upstream="$cache/$source_name"
    if ! verified "$upstream" "$upstream_sha"; then
        upstream="$work/download.zip"
        curl --fail --silent --show-error --location --retry 3 \
            "https://github.com/3MFConsortium/lib3mf/releases/download/v$version/$source_name" \
            -o "$upstream"
        verified "$upstream" "$upstream_sha" || { echo "Unexpected lib3mf source checksum" >&2; exit 1; }
    fi
    python3 internal/mesh/source_archive.py "$upstream" "$work/build-source.zip"
    verified "$work/build-source.zip" "$source_sha" || { echo "Unexpected source kit checksum" >&2; exit 1; }
    mv -fT "$work/build-source.zip" "$source_zip"
fi

library="$bindings/binaries/lib3mf.so"
if [[ $target == linux ]]; then
    echo "6d2905faee1960a5f4a40032c73139696c64f63fee3230c279ed1e4086e97ac3  $library" | sha256sum -c -
else
    unzip -q "$source_zip" -d "$work/source"
    # The upstream MinGW branch narrows paths to the active code page. Enable
    # the same wide Windows API as the MSVC branch so Unicode paths round-trip.
    python3 - "$work/source/Source/Common/Platform" <<'PY'
from pathlib import Path
import sys

for kind in ("Import", "Export"):
    path = Path(sys.argv[1]) / f"NMR_{kind}Stream_Native.cpp"
    source = path.read_text()
    guard = "#if defined(_WIN32) && !defined(__MINGW32__)"
    if source.count(guard) != 1:
        raise SystemExit(f"Unexpected lib3mf Windows path handling in {path.name}")
    path.write_text(source.replace(guard, "#if defined(_WIN32)"))
PY

    # lib3mf spells a Windows SDK header in uppercase. Debian's sysroot is
    # case sensitive and provides it as windows.h.
    mkdir "$work/headers"
    printf '#include <windows.h>\n' > "$work/headers/Windows.h"
    uv venv "$work/tools"
    uv pip install --python "$work/tools/bin/python" cmake==3.31.6 ninja==1.11.1.4
    export PATH="$work/tools/bin:$PATH"
    export CMAKE_GENERATOR=Ninja
    # lib3mf starts nested CMake builds, which must also see this toolchain.
    export CMAKE_TOOLCHAIN_FILE="$work/mingw.cmake"
    cat > "$CMAKE_TOOLCHAIN_FILE" <<'CMAKE'
set(CMAKE_SYSTEM_NAME Windows)
set(CMAKE_SYSTEM_PROCESSOR AMD64)
set(CMAKE_C_COMPILER x86_64-w64-mingw32-gcc-posix)
set(CMAKE_CXX_COMPILER x86_64-w64-mingw32-g++-posix)
set(CMAKE_RC_COMPILER x86_64-w64-mingw32-windres)
CMAKE
    cmake -S "$work/source" -B "$work/obj" -DCMAKE_BUILD_TYPE=Release \
        -DLIB3MF_TESTS=OFF -DLIB3MF_BUILD_SHARED=ON \
        -DCMAKE_C_FLAGS="-ffile-prefix-map=\"$work\"=/build" \
        -DCMAKE_CXX_FLAGS="-I\"$work/headers\" -ffile-prefix-map=\"$work\"=/build" \
        -DCMAKE_SHARED_LINKER_FLAGS="-static -static-libgcc -static-libstdc++ -Wl,--no-insert-timestamp"
    cmake --build "$work/obj" --parallel "$(nproc)"
    library="$work/obj/lib3mf.dll"
fi
python3 internal/mesh/package_native.py "$target" "$library" "$bindings/LICENSE" "$source_zip"
