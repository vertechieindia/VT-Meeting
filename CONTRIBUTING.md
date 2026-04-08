# Contributing to VT-Meeting

This document defines a **predictable Git workflow** so many engineers can work in parallel without
undoing each other’s work, breaking `main`, or shipping changes that are hard to review or operate.

---

## 1. Branching model

| Branch          | Purpose                                                                           | Protected?                                                   |
| --------------- | --------------------------------------------------------------------------------- | ------------------------------------------------------------ |
| **`main`**      | **Releasable** history: always deployable, always green CI.                       | **Yes** — no direct pushes (see §4).                         |
| **`develop`**   | **Optional** integration branch for teams that want a staging line before `main`. | Recommended protected like `main`, or unprotected if unused. |
| **`feature/*`** | New functionality (e.g. `feature/session-recording-ui`).                          | No                                                           |
| **`fix/*`**     | Bug fixes and hotfix prep (e.g. `fix/redis-reconnect-loop`).                      | No                                                           |

### Naming

- Use **lowercase**, **hyphens**, short **kebab-case** slugs: `feature/oauth-middleware`,
  `fix/turn-credential-ttl`.
- **Prefix** with `feature/` or `fix/` so automation and humans can filter history and apply
  policies.

### WHY these rules exist

- **`main` as the single source of truth for production** avoids “which branch did we deploy?”
  confusion and makes rollbacks and audits possible.
- **Feature/fix prefixes** make intent obvious in `git log`, support release notes, and pair cleanly
  with conventional commit messages (§2).
- **`develop` is optional** so small teams are not forced into GitFlow overhead; add it when you
  need a buffer between integration and release.

### Typical flows

**Without `develop` (default for small teams)**

```text
feature/my-work ──PR──► main
```

**With `develop`**

```text
feature/my-work ──PR──► develop ──PR──► main
```

Hotfixes: branch from the **tag or commit** that is in production (`fix/...`), then merge to `main`
(and backport to `develop` if it exists).

---

## 2. Commit message format (Conventional Commits)

Use this pattern:

```text
<type>(optional-scope): <short description in imperative mood>

[optional body]

[optional footer(s)]
```

### Primary types (use these first)

| Type            | When to use                                                                              |
| --------------- | ---------------------------------------------------------------------------------------- |
| **`feat:`**     | New user-visible behavior or API capability.                                             |
| **`fix:`**      | Bug fix or correction to incorrect behavior.                                             |
| **`refactor:`** | Internal change that **does not** change intended behavior (structure, rename, extract). |
| **`chore:`**    | Tooling, deps, CI, formatting-only, docs that are not product documentation.             |

Other common types (also valid): `docs:`, `test:`, `perf:`, `ci:`, `build:`.

### Examples

```text
feat(realtime): add room presence fan-out on reconnect
fix(api): return 503 when idempotency store unavailable
refactor(workers): extract recording job envelope parser
chore: bump ruff and pre-commit hooks
```

### Contract-related commits

When a change **only or primarily** touches **`shared/contracts/**`\*\* (OpenAPI, protobuf, JSON
Schema), make intent obvious in history and reviews:

- Prefer a **scope** that names the surface, e.g. `feat(api): export OpenAPI for /sessions`,
  `chore(proto): add buf module for new service`, or
- Add a line in the **commit body** such as:
  `contract: OpenAPI v1 — document new optional query param on /health/ready`.

Use this together with the PR template **Contract changes** section so reviewers see impact before
merging.

### WHY this format exists

- **Machine-readable history** enables changelogs, semantic versioning hints, and safer automation.
- **Imperative mood** (“add”, not “added”) matches Git’s own style and stays short in
  `git log --oneline`.
- **Scoped messages** (`feat(api):`) help reviewers route attention without opening the diff first.

### Enforcement

Install **commit-msg** hooks (see [docs/project/ENGINEERING.md](docs/project/ENGINEERING.md)) so locally invalid messages are
caught before they enter shared history.

---

## 3. Pull requests (required path to `main`)

Every change to **`main`** (and to **`develop`**, if used) goes through a **Pull Request**.

### PR rules (non-negotiable)

| Rule                                                       | WHY                                                                                                      |
| ---------------------------------------------------------- | -------------------------------------------------------------------------------------------------------- |
| **No direct commits to `main`**                            | Prevents unreviewed code and broken CI from landing on the release line; preserves auditability.         |
| **At least one approving review**                          | Catches design mistakes, security issues, and operational blind spots; shares ownership of the codebase. |
| **CI must pass** (lint, tests, pre-commit / agreed checks) | “Green main” is the default contract for deployability and bisecting regressions.                        |

### Author responsibilities

- Keep PRs **small and focused** when possible (easier review, safer revert).
- Fill in the **PR template** (`.github/pull_request_template.md`).
- Respond to review comments or explicitly resolve threads before merge.

### CI (GitHub Actions)

The **`CI`** workflow (`.github/workflows/ci.yml`) runs on every pull request and on pushes to
`main`. The **`contracts`** job runs first (**generate** + **`git diff`**, **OpenAPI breaking** via
**oasdiff** on PRs, **`validate:contracts`**). **`lint`** and **`test`** run in parallel only after
contracts pass; the aggregate **`CI / Lint, test, contracts`** job is the usual branch-protection
target. Details: [docs/project/ENGINEERING.md](docs/project/ENGINEERING.md).

### Maintainer / platform settings (GitHub)

Configure **branch protection** on `main` (and `develop` if used):

- Require a **pull request** before merging.
- Require **at least 1 approval**.
- Require **status checks** to pass (CI + any required jobs).
- **Restrict who can push** to `main` (admins only for emergencies, still via PR when possible).
- Optional: **require linear history** or **squash merge** — pick one team-wide policy and document
  it here if it diverges from defaults.

These settings cannot be fully expressed in-repo; they live in the hosting provider’s UI. This
document is the **policy** those settings should implement.

---

## 4. Code review checklist (for reviewers)

Reviewers should explicitly consider the following. **If something is missing, request it or
document why it is out of scope.**

### Readability

- [ ] **Names and structure** match domain language (sessions, rooms, recordings — not vague `data`
      / `handler2`).
- [ ] **Control flow** is easy to follow; deeply nested blocks are justified or refactored.
- [ ] **Comments** explain **why**, not what the syntax already says.

**WHY:** Code is read far more often than written. Readability reduces bugs in the next change and
speeds onboarding.

### Test coverage

- [ ] **New behavior** has automated tests where practical (unit/integration per service
      conventions).
- [ ] **Bug fixes** include a regression test or a clear reason why one is impossible (e.g.
      timing-only flake documented + tracked).

**WHY:** Tests encode intent and prevent the same failure from shipping twice; they are the cheapest
insurance in a long-lived system.

### No unnecessary duplication

- [ ] No **copy-paste** of large blocks without a plan (DRY within reason).
- [ ] Shared logic lives in the **right layer** (domain vs infra vs contracts — see architecture
      docs), not “whatever file was open.”

**WHY:** Duplication doubles the cost of fixes and divergent behavior; misplaced shared code creates
hidden coupling between services.

### Error handling

- [ ] **Errors are handled deliberately** — logged with context, mapped to correct HTTP/WS codes, no
      silent `except:` or swallowed failures.
- [ ] **User-visible failures** are actionable (message or code), not raw stack traces in
      production.

**WHY:** Distributed systems fail at boundaries; vague errors waste on-call time and erode trust in
the product.

---

## 5. Quick reference

| I want to… | Do this                                                                      |
| ---------- | ---------------------------------------------------------------------------- |
| Start work | `git checkout main && git pull && git checkout -b feature/short-description` |
| Commit     | `git commit` — message must match §2 (commit-msg hook)                       |
| Open PR    | Push branch → open PR against `main` (or `develop`) → use template           |
| Merge      | After review + green CI → squash or merge per team policy                    |

Questions: open a discussion with maintainers or update this file via PR.
