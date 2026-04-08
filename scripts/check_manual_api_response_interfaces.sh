#!/usr/bin/env bash
# Fail if hand-written *Response interfaces appear outside generated/ (API shapes belong in OpenAPI types).
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

matches=()
if command -v rg >/dev/null 2>&1; then
  while IFS= read -r line; do
    [ -n "$line" ] && matches+=("$line")
  done < <(rg --line-number '^\s*export\s+interface\s+\w+Response\b' apps/web/src \
    --glob '!**/generated/**' \
    --glob '!**/node_modules/**' 2>/dev/null || true)
else
  while IFS= read -r -d '' f; do
    case "$f" in *generated*) continue ;; esac
    if grep -qE '^\s*export\s+interface\s+\w+Response\b' "$f" 2>/dev/null; then
      matches+=("$f")
    fi
  done < <(find apps/web/src -type f \( -name '*.ts' -o -name '*.tsx' \) ! -path '*/generated/*' ! -path '*/node_modules/*' -print0 2>/dev/null || true)
fi

if [ "${#matches[@]}" -gt 0 ]; then
  printf '%s\n' "${matches[@]}" >&2
  echo "check_manual_api_response_interfaces: found manual *Response interfaces under apps/web/src." >&2
  echo "Use types from @/generated/openapi/schema instead." >&2
  exit 1
fi

echo "check_manual_api_response_interfaces: OK."
