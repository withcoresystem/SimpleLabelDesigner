#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT="$ROOT/web/wasm"
mkdir -p "$OUT"

echo "Building SLD WASM core..."
cd "$ROOT/wasm"
GOOS=js GOARCH=wasm go build -tags sld_web -trimpath -ldflags="-s -w" -o "$OUT/sld.wasm" .
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$OUT/wasm_exec.js"

ls -lh "$OUT/sld.wasm" "$OUT/wasm_exec.js"
