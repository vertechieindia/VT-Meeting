## Summary

<!-- What does this PR change and why? Link tickets/issues. -->

## Type of change

- [ ] `feat` — new capability
- [ ] `fix` — bug fix
- [ ] `refactor` — behavior-preserving internal change
- [ ] `chore` — tooling, deps, CI, non-product docs
- [ ] Other (describe):

## Contract changes

<!-- If you touch shared/contracts (OpenAPI, proto, JSON Schema), reviewers need explicit intent. -->

- [ ] **This PR does not change API or wire contracts** (`shared/contracts/**` untouched).
- [ ] **This PR changes contracts** — I have described impact below (clients, realtime, versioning).

**If contracts changed:** what is affected (HTTP, gRPC, WS), and whether this is **additive** or
**breaking** (e.g. new `v2/` vs edits under `v1/`)?

<!-- Example: contract: OpenAPI — added optional field on GET /sessions; WS v1 unchanged. -->

## Checklist

### Author

- [ ] I have read [CONTRIBUTING.md](../CONTRIBUTING.md) (branching, commits, review expectations).
- [ ] Commit messages follow **Conventional Commits** (`feat:`, `fix:`, `refactor:`, `chore:`). For
      contract-only work, use a clear scope (e.g. `feat(api): …`, or describe in the PR body).
- [ ] I have run **`npm run lint`** / **`make lint`** (or equivalent) locally where relevant.
- [ ] I have run **`make verify`** (or `npm run verify`) before push when changing API, contracts,
      or cross-cutting behavior.
- [ ] I have added or updated **tests** when behavior changed, or explained why not.

### Reviewer — please confirm

- [ ] **Readability** — structure and naming are clear; no needless complexity.
- [ ] **Test coverage** — new paths are covered or gap is justified.
- [ ] **No harmful duplication** — no large copy-paste without a shared abstraction plan.
- [ ] **Error handling** — failures are visible, logged, and user-facing errors are actionable.

## Testing

<!-- How did you verify this? Commands, manual steps, screenshots for UI. -->

## Risk / rollout

<!-- Migrations, feature flags, backwards compatibility, monitoring. “None” is fine. -->

## Related

<!-- Fixes #123. See also #456. -->
