#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SRC="$ROOT/appicon.png"
OUT="$ROOT/web/icons"
mkdir -p "$OUT"

if command -v magick >/dev/null 2>&1; then
  IMAGE=magick
else
  IMAGE=convert
fi

"$IMAGE" "$SRC" -resize 512x512 "$OUT/icon-512.png"
"$IMAGE" "$SRC" -resize 192x192 "$OUT/icon-192.png"
ls -lh "$OUT/icon-192.png" "$OUT/icon-512.png"
