#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PORT="${1:-8080}"

cd "$ROOT"
echo "PWA:  http://127.0.0.1:${PORT}/"
echo "Test: http://127.0.0.1:${PORT}/test/editor-ui.html"
exec python3 "$ROOT/scripts/dev_server.py" "$PORT"
