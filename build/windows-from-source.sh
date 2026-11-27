#!/usr/bin/env bash
# Compatibility entry point for the source-built Windows release.
set -euo pipefail
cd "$(dirname "$0")/.."
exec just windows "$@"
