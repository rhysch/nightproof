#!/bin/sh
set -eu
cd "$(dirname "$0")"
if command -v npm >/dev/null && [ ! -f node_modules/@future-agi/omega-core/package.json ]; then
 npm ci --ignore-scripts --no-audit --no-fund --fetch-retries=1 || echo "Omega unavailable. Starting Go-only mode."
fi
exec go run -buildvcs=false . "$@"
