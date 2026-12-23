#!/bin/bash
cd "$(dirname "$0")"
if ! command -v go >/dev/null 2>&1; then
  echo "Install Go 1.22 or newer, then run Start.command again."
  read -r -p "Press Enter to close..."
  exit 1
fi
if command -v npm >/dev/null 2>&1 && [ ! -f node_modules/@future-agi/omega-core/package.json ]; then
  npm ci --ignore-scripts --no-audit --no-fund || echo "Omega install failed. Starting local Go mode."
fi
go run -buildvcs=false .
