#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")" && pwd)"
ADDR="${CEX_ADDR:-:8090}"

echo "==> [1/3] Building Go CEX Core Engine..."
cd "$ROOT_DIR/backend"
go build -buildvcs=false -o bin/cex-server ./cmd/cex-server

echo "==> [2/3] Building OKX Pro Frontend..."
cd "$ROOT_DIR/frontend"
if [ ! -d node_modules ]; then
  npm install --no-audit --no-fund
fi
npm run build

echo "==> [3/3] Launching OKX Pro CEX Server on http://localhost${ADDR} ..."
cd "$ROOT_DIR/backend"
exec ./bin/cex-server -addr "$ADDR" -static "$ROOT_DIR/frontend/dist"
