#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PORT="${1:-8443}"
CERT_DIR="$ROOT/.certs"
CERT="$CERT_DIR/dev-cert.pem"
KEY="$CERT_DIR/dev-key.pem"

mkdir -p "$CERT_DIR"
if [[ ! -f "$CERT" || ! -f "$KEY" ]]; then
  echo "Generating self-signed certificate in $CERT_DIR"
  openssl req -x509 -newkey rsa:2048 -nodes \
    -keyout "$KEY" -out "$CERT" -days 2 \
    -subj "/CN=127.0.0.1" >/dev/null 2>&1
fi

echo "HTTPS dev server: https://127.0.0.1:${PORT}/"
echo "Test: https://127.0.0.1:${PORT}/test/editor-ui.html"
echo "Chrome needs --ignore-certificate-errors for this self-signed cert."
echo
exec python3 "$ROOT/scripts/dev_server.py" "$PORT" --cert "$CERT" --key "$KEY"
