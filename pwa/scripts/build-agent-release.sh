#!/usr/bin/env bash
# Build agent release artifacts with the production PWA origin baked in.
#
# Usage:
#   scripts/build-agent-release.sh https://your-domain.example [version]
#
# The origin may be a comma-separated list. Loopback/localhost origins are
# always allowed by the agent; end users do not need to pass -allowed-origins.
set -euo pipefail

origin="${1:-}"
version="${2:-1.4.2}"
if [ -z "$origin" ]; then
  echo "usage: $0 <pwa-origin[,more-origins]> [version]" >&2
  exit 1
fi

root="$(cd "$(dirname "$0")/.." && pwd)"
out="$root/build/agent-release"
stage="$root/build/agent-stage"
rm -rf "$out" "$stage"
mkdir -p "$out/windows" "$out/linux" "$stage"
cd "$root/agent"

ldflags="-s -w -X main.defaultAllowedOrigins=${origin} -X main.version=${version}"

CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$ldflags" -o "$out/windows/sld-agent.exe" .
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$ldflags" -o "$out/linux/sld-agent" .
chmod +x "$out/linux/sld-agent"

cat > "$out/windows/start-agent.cmd" <<'CMD'
@echo off
setlocal
cd /d "%~dp0"
if not exist data mkdir data
if not exist data\jobs mkdir data\jobs
sld-agent.exe -listen 127.0.0.1:17890 -jobs data\jobs -token-file data\agent-token -pair-file data\pair-code.txt -printers-file data\printers.json %*
echo.
pause
CMD

cat > "$out/linux/start-agent.sh" <<'SH'
#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p data/jobs
exec ./sld-agent -listen 127.0.0.1:17890 -jobs data/jobs -token-file data/agent-token -pair-file data/pair-code.txt -printers-file data/printers.json "$@"
SH
chmod +x "$out/linux/start-agent.sh"

(cd "$out/windows" && zip -q "$out/sld-agent-windows-amd64.zip" sld-agent.exe start-agent.cmd)
tar -C "$out/linux" -czf "$out/sld-agent-linux-amd64.tar.gz" sld-agent start-agent.sh

sha256sum "$out/sld-agent-windows-amd64.zip" "$out/sld-agent-linux-amd64.tar.gz" | sed "s#$out/##" > "$out/SHA256SUMS"
echo "Built agent ${version} in $out with allowed origin(s): $origin"
echo "Publish sld-agent-windows-amd64.zip, sld-agent-linux-amd64.tar.gz and SHA256SUMS to GitHub Releases."
