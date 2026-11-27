set shell := ["bash", "-eu", "-o", "pipefail", "-c"]

frontend:
    cd frontend && npm ci && npm run build

linux: frontend
    bash internal/mesh/prepare.sh linux
    python3 internal/gridflock/prepare.py
    mkdir -p dist/linux-amd64
    CGO_ENABLED=1 GOARCH=amd64 go build -trimpath -buildvcs=false -tags production -ldflags="-s -w -buildid=" -o dist/linux-amd64/printshelf .

windows output_dir="dist/windows-x64": frontend
    #!/usr/bin/env bash
    set -euo pipefail
    bash internal/mesh/prepare.sh windows
    python3 internal/gridflock/prepare.py --windows
    x86_64-w64-mingw32-windres -i build/windows.rc -O coff -o resource_windows_amd64.syso
    output_dir={{quote(output_dir)}}
    mkdir -p -- "$output_dir"
    # Explorer can read the icon as soon as the final filename appears.
    staging=$(mktemp -d -- "$output_dir/.printshelf-build.XXXXXXXX")
    trap 'rm -f -- "$staging/PrintShelf.exe"; rmdir -- "$staging"' EXIT
    go-windows-amd64 build -trimpath -buildvcs=false -tags production -ldflags="-s -w -buildid= -H=windowsgui -extldflags=-Wl,--no-insert-timestamp" -o "$staging/PrintShelf.exe" .
    mv -fT -- "$staging/PrintShelf.exe" "$output_dir/PrintShelf.exe"

test:
    bash internal/mesh/prepare.sh linux
    go test ./...

release:
    bash build/package-release.sh
