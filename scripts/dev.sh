#!/usr/bin/env bash
# Local development entrypoint — orchestrate with tmux, compose, or process manager in production.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

echo "VT-Meeting dev (stub)"
echo ""
echo "Run in separate terminals:"
echo "  1) cd apps/web && cp -n .env.example .env 2>/dev/null || true && npm run dev"
echo "  2) cd services/api && pip install -e '.[dev]' && cp -n .env.example .env 2>/dev/null || true && python -m vt_api"
echo "  3) cd services/realtime && cp -n .env.example .env 2>/dev/null || true && go run ./cmd/server"
echo "  4) cd services/workers && pip install -e '.[dev]' && cp -n .env.example .env 2>/dev/null || true && python -m vt_workers"
echo ""
echo "From repo root after 'make install':"
echo "  npm run dev -w web"
