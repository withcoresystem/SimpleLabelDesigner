#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BUILD="$ROOT/.build"
PORT="${PORT:-18080}"
PAIR_CODE="${PAIR_CODE:-123456}"
CHROME_BIN="${CHROME_BIN:-$(command -v google-chrome || command -v chromium || true)}"

if [[ -z "$CHROME_BIN" ]]; then
  echo "Chrome/Chromium not found. Set CHROME_BIN." >&2
  exit 1
fi

mkdir -p "$BUILD/jobs"
rm -rf "$BUILD/jobs"/* "$BUILD/agent-token" "$BUILD/pair-code.txt"
PROFILE="$(mktemp -d /tmp/sld-chrome-smoke.XXXXXX)"

echo "== agent tests =="
(cd "$ROOT/agent" && go test ./...)
(cd "$ROOT/agent" && go build -o "$BUILD/sld-agent" .)

if [[ ! -f "$ROOT/web/wasm/sld.wasm" ]]; then
  "$ROOT/scripts/build-wasm.sh"
fi

cleanup() {
  local code=$?
  [[ -n "${AGENT_PID:-}" ]] && kill "$AGENT_PID" 2>/dev/null || true
  [[ -n "${HTTP_PID:-}" ]] && kill "$HTTP_PID" 2>/dev/null || true
  wait 2>/dev/null || true
  rm -rf "${PROFILE:-}"
  exit "$code"
}
trap cleanup EXIT

"$BUILD/sld-agent" \
  -listen 127.0.0.1:17890 \
  -jobs "$BUILD/jobs" \
  -token-file "$BUILD/agent-token" \
  -pair-file "$BUILD/pair-code.txt" \
  -pair-code "$PAIR_CODE" \
  >"$BUILD/agent.log" 2>&1 &
AGENT_PID=$!

python3 "$ROOT/scripts/dev_server.py" "$PORT" >"$BUILD/http.log" 2>&1 &
HTTP_PID=$!

for _ in {1..50}; do
  if curl -fsS "http://127.0.0.1:17890/v1/health" >/dev/null 2>&1; then break; fi
  sleep 0.2
done
curl -fsS "http://127.0.0.1:17890/v1/health" >/dev/null

echo "== PWA editor smoke test =="
OUT="$(timeout 240 "$CHROME_BIN" \
  --headless=new --no-sandbox --disable-gpu --disable-dev-shm-usage \
  --user-data-dir="$PROFILE" \
  --virtual-time-budget=200000 \
  --dump-dom "http://127.0.0.1:${PORT}/test/editor-ui.html" \
  2>"$BUILD/chrome.log" || true)"
if ! grep -q 'data-state="done"' <<<"$OUT"; then
  echo "--- test state ---"
  grep -o 'data-state="[^"]*"' <<<"$OUT" | head || true
  grep -o '<span class="[^"]*">[^<]*' <<<"$OUT" | head -30 || true
  echo "--- agent log ---"
  tail -20 "$BUILD/agent.log" || true
  echo "--- chrome log ---"
  tail -20 "$BUILD/chrome.log" || true
  exit 1
fi
grep -o '<span class="ok">[^<]*' <<<"$OUT" | sed 's/<span class="ok">/  /'
echo "== PASS =="
