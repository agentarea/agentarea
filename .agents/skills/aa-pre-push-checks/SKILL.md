---
name: aa-pre-push-checks
description: Use before pushing, force-pushing, opening or marking a PR ready, or claiming that checks pass on an agentarea branch, to select the smallest set of local checks that actually covers the outgoing diff instead of running the whole monorepo suite or trusting `make preflight` to mirror CI.
---

# AgentArea Pre-Push Checks

This is a polyglot monorepo: the Go platform, Next.js webapp, a Node CLI, Helm
charts. CI splits along those seams and skips everything your
diff does not touch. Match that. Running the whole suite for a one-package change
wastes minutes; running nothing and hoping wastes a CI round-trip.

`make preflight` exists and is useful, but **it is not a mirror of CI** despite
its header comment saying it mirrors `ci.yml`. The gaps are listed below. Never
report "preflight passed" as evidence that CI will pass.

## Find what the diff touches

CI's `changes` job classifies the diff with `dorny/paths-filter`
(`.github/workflows/ci.yml`). Every downstream job runs only if its filter
matched. Reproduce that classification first:

```sh
git status --short --branch
git diff --name-only "$(git merge-base HEAD origin/main)"...HEAD
```

Use the live PR base when it is not `main`. Map the changed paths through the
same filters CI uses:

| Changed path | Filter | Jobs that wake up |
|---|---|---|
| `agentarea-platform/**` | `go` | `go-check`, `go-db`, `docker-platform` (main) |
| `agentarea-platform/Dockerfile.runner`, `sandbox-runtime/**`, the runner binaries | `mcp_runner` | `docker-agentarea-mcp-runner`, `docker-agentarea-mcp-runner-locked` (main) |
| `agentarea-webapp/**` | `webapp` | `webapp-lint`, `webapp-build` |
| `agentarea-cli/**` | `cli` | `cli-test` |

`ci-required` is the aggregate gate; it treats a legitimately skipped job as a
pass, so an unmatched filter is not a hidden failure.

## Run the check CI will run

Run the command CI runs, not an approximation of it. Each of these is copied
from the job of the same name in `.github/workflows/ci.yml`.

**`go-check`** — from the repo root. The golangci-lint version is pinned in
`agentarea-platform/Makefile` (`GOLANGCI_LINT_VERSION`) and in the job; a locally
installed one of another version does not prove the pinned one is clean.

```sh
make -C agentarea-platform check
```

**`go-db`** — the schema-backed suites, which skip without a disposable
Postgres. If the diff touches `internal/schema/migrations/` or a repository:

```sh
make db-test-up
export AGENTAREA_DB_TEST_URL=postgres://postgres:postgres@localhost:55432/agentarea_test?sslmode=disable
make -C agentarea-platform check-db
make db-test-down
```

Never run them against a shared or live database.

**`webapp-lint` / `webapp-build`** — the build doubles as the type check, and a
type error fails CI even though the standalone type-check step is warn-only.

```sh
cd agentarea-webapp
pnpm install --frozen-lockfile
pnpm run lint
pnpm run build
```

That is the whole webapp gate: **no CI job runs `pnpm test` or Playwright here**.
So `vitest` passing is not push evidence, and a red `vitest` file that only
asserts rendered markup is a test to delete, not a push blocker
(`agentarea-webapp/AGENTS.md` §"TESTS (THIS DIR)"). What a UI diff owes instead
is the surface exercised: run the app and drive the changed screen, or
`pnpm test:e2e:smoke` against a stand already on :3000 when the diff moves a
whole flow.

A UI diff also owes a conventions pass. Lint and build accept a page that
hand-rolls a search box, header button or table its sibling page gets from a
shared component, so the mismatch only shows on screen:

1. Check every changed screen against `agentarea-webapp/Design.md`
   §"New-component checklist" and `agentarea-webapp/AGENTS.md` §CONVENTIONS and
   §ANTI-PATTERNS. Done when each item holds or the diff is fixed to hold it.
2. Open the sibling screen that renders the same kind of thing — the other tab
   of the same section, the neighbouring list page — and compare header, primary
   button, search, view toggle and table. Done when each shared element is the
   same component, in the same place, at the same size.

To drive a screen logged in on a local stand, `createKratosUser` and
`installBrowserSession` in `agentarea-webapp/tests/e2e/helpers/real-stack.ts`
mint a session cookie through Kratos admin on `:4434`; `deleteKratosUser`
removes the identity afterwards. That user lands in its own empty personal
workspace, so a screen whose look depends on data — a populated list, a
connected provider — needs that data created first.

**`cli-test`**:

```sh
cd agentarea-cli && pnpm install --frozen-lockfile && pnpm run test
```

Helm chart README, Helm lint, and env-template drift live in a separate
workflow (`validate-helm.yml`) and are covered by `make preflight`. If the diff
touches `charts/`, run those. A diff that changes the API surface also owes the
live-stack fuzz (`api-fuzz` in `integration-tests.yml`): against a running stack,
`make -C agentarea-platform test-api-fuzz` with `AGENTAREA_API_URL`,
`AGENTAREA_AUTH_KRATOS_URL` and `AGENTAREA_AUTH_KRATOS_ADMIN_URL` set.

## Where `make preflight` falls short

`scripts/preflight.sh` predates several CI jobs and its comments have drifted
from `ci.yml`. Treat these as uncovered:

- **`version-check`, `env-naming`, `jwks-perms-check`, `cli-test`, `mcp-base-test`
  and the image builds are not run at all.** `agentarea-cli` is invisible to preflight.

preflight does cover things CI splits into other workflows —
helm-docs, helm lint, env templates — so it is worth running, just not worth
believing on its own.

Fix the script when you hit one of these rather than working around it here; a
skill that documents a lie is worse than a script that tells the truth.

`detect-secrets` runs on every pull request and not in `make check`. It fails on
anything shaped like a credential, an invented one in a test included. Build the
value in the test (`"AKIA" + strings.Repeat(...)`) instead of adding it to
`.secrets.baseline`, which would then hide a real one on that line.

## Handle failures

If a relevant check fails, fix it or explain the blocker. Do not push and hope CI
differs — it will not, and the round-trip costs more than the fix.

If a failure looks environment-specific, prove it: record the exact command, the
failing test, and the platform-specific mismatch, then confirm the checks that
are not platform-dependent still pass. Some triggers unit tests fail on `main`
independently of any branch; confirm against a clean checkout of the base before
attributing a failure to your diff.

## Push

```sh
git push
gh pr checks
```

Report pending checks as pending. Inspect a CI failure before attributing it to
the environment. For a history rewrite, fetch the current remote head, record its
OID, and push with `--force-with-lease=<branch>:<oid>` so a concurrent update
aborts the push; bare `--force` discards a teammate's work silently.
