#!/usr/bin/env bash
# Run in the unpacked source bundle on Linux.
set -euo pipefail
cd -- "$(dirname -- "$0")"
export LC_ALL=C
sha256sum --quiet -c SHA256SUMS
while IFS=$'\t' read -r original archive destination url fallback; do
    if [[ "$original" == sha256 || "$destination" == mxe/pkg ]]; then
        continue
    fi
    mkdir -p -- "$destination"
    tar --extract --file="repositories/$archive" --directory="$destination" --strip-components=1
done < sources.tsv
patch -d mxe -p1 --forward < mxe-source-checksums.patch
