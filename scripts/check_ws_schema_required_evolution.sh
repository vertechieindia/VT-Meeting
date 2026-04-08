#!/usr/bin/env bash
# Fail if a WS JSON Schema under v1 gains NEW required fields vs PR base (breaks old clients).
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

WS_DIR="shared/contracts/schemas/v1/ws"

if [ -z "${BASE_SHA:-}" ]; then
  echo "check_ws_schema_required_evolution: BASE_SHA unset; skipping." >&2
  exit 0
fi

if ! command -v jq >/dev/null 2>&1; then
  echo "check_ws_schema_required_evolution: jq not found; skipping." >&2
  exit 0
fi

if [ ! -d "$ROOT/$WS_DIR" ]; then
  exit 0
fi

ERR=0
for f in "$ROOT/$WS_DIR"/*.json; do
  [ -f "$f" ] || continue
  rel=${f#"$ROOT/"}
  if ! git cat-file -e "${BASE_SHA}:${rel}" 2>/dev/null; then
    echo "check_ws_schema_required_evolution: new file ${rel} (no base); OK." >&2
    continue
  fi
  TMP="$(mktemp)"
  git show "${BASE_SHA}:${rel}" >"$TMP"
  if comm -23 <(jq -r '.required[]?' "$f" | sort -u) <(jq -r '.required[]?' "$TMP" | sort -u) | grep -q .; then
    echo "::error::${rel}: new required field(s) vs base (breaks existing WS clients):" >&2
    comm -23 <(jq -r '.required[]?' "$f" | sort -u) <(jq -r '.required[]?' "$TMP" | sort -u) >&2 || true
    ERR=1
  fi
  rm -f "$TMP"
done

if [ "$ERR" -ne 0 ]; then
  echo "check_ws_schema_required_evolution: add schemas/v2 or get explicit approval." >&2
  exit 1
fi
echo "check_ws_schema_required_evolution: OK (no new required fields vs base)."
