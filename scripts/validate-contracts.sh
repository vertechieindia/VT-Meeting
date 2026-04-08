#!/usr/bin/env bash
# Validate OpenAPI / proto when shared/contracts changes (pre-push).
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if ! git rev-parse --git-dir >/dev/null 2>&1; then
  echo "validate-contracts: not a git repository; skipping." >&2
  exit 0
fi

resolve_range() {
  if [ -n "${PRE_COMMIT_FROM_REF:-}" ] && [ -n "${PRE_COMMIT_TO_REF:-}" ]; then
    echo "${PRE_COMMIT_FROM_REF}...${PRE_COMMIT_TO_REF}"
    return
  fi
  if git rev-parse --verify origin/main >/dev/null 2>&1; then
    echo "origin/main...HEAD"
    return
  fi
  if git rev-parse --verify main >/dev/null 2>&1; then
    echo "main...HEAD"
    return
  fi
  echo ""
}

RANGE="$(resolve_range)"
if [ -z "$RANGE" ]; then
  echo "validate-contracts: no base branch; skipping." >&2
  exit 0
fi

base="${RANGE%%...*}"
if ! git rev-parse --verify "$base" >/dev/null 2>&1; then
  echo "validate-contracts: cannot resolve ${base}; skipping." >&2
  exit 0
fi

changed=()
while IFS= read -r line; do
  [ -n "$line" ] && changed+=("$line")
done < <(git diff --name-only "$RANGE" 2>/dev/null | grep -E '^shared/contracts/' || true)

if [ "${#changed[@]}" -eq 0 ]; then
  echo "validate-contracts: no shared/contracts changes in ${RANGE}." >&2
  exit 0
fi

echo "validate-contracts: inspecting ${#changed[@]} path(s) under shared/contracts..." >&2

proto_changed=false
openapi_files=()
for f in "${changed[@]}"; do
  if [[ "$f" =~ ^shared/contracts/proto/.*\.proto$ ]]; then
    proto_changed=true
  fi
  if [[ "$f" =~ ^shared/contracts/openapi/.*\.(yaml|yml|json)$ ]]; then
    openapi_files+=("$f")
  fi
done

if $proto_changed; then
  if command -v buf >/dev/null 2>&1; then
    (cd "$ROOT/shared/contracts/proto/v1" && buf lint)
  else
    echo "validate-contracts: buf not installed — skipping proto lint locally (CI enforces buf)." >&2
  fi
fi

if [ "${#openapi_files[@]}" -gt 0 ]; then
  python3 "$ROOT/scripts/validate_openapi_files.py" "$ROOT" "${openapi_files[@]}"
fi

echo "validate-contracts: OK." >&2
exit 0
