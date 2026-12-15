#!/usr/bin/env bash
# Deploy the built PWA static root to Cloudflare Pages.
#
# Usage:
#   scripts/deploy-pages.sh [project-name] [branch]
#
# Defaults: project name `sld`, branch `main`. Requires an authenticated
# wrangler session (`npx wrangler login`) or CLOUDFLARE_API_TOKEN with
# Account > Cloudflare Pages:Edit.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
project="${1:-${PAGES_PROJECT:-sld}}"
branch="${2:-main}"

if [[ ! -f "$root/web/index.html" || ! -f "$root/web/manifest.webmanifest" ]]; then
  echo "web/ is not built. Run:" >&2
  echo "  (cd web-svelte && npm ci && npm run build)" >&2
  echo "  ./scripts/build-wasm.sh" >&2
  exit 1
fi
if [[ ! -f "$root/web/wasm/sld.wasm" ]]; then
  echo "web/wasm/sld.wasm is missing (gitignored build artifact). Run ./scripts/build-wasm.sh" >&2
  exit 1
fi
if ! grep -q 'src="/assets/' "$root/web/index.html"; then
  echo "web/index.html does not reference root-absolute assets; rebuild with base '/'." >&2
  exit 1
fi

echo "Deploying $root/web to Cloudflare Pages project '$project' (branch '$branch')"
exec npx --yes wrangler@4 pages deploy "$root/web" --project-name "$project" --branch "$branch"
