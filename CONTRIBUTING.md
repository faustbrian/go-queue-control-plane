# Contributing

## Before Editing

1. Read [`AGENTS.md`](AGENTS.md) and the affected package's docs.
2. Run focused standalone Go tests for the affected package.
3. Identify direct consumers of any changed public package.
4. Preserve unrelated work and generated/corpus provenance.

## Changes

Keep commits focused and conventional. Update every affected changelog with
the behavior and migration impact. Public API changes require compatibility
evidence and documentation. Specification behavior requires a decision record,
fixture coverage, and interoperability evidence.

New direct dependencies and dependency updates must follow the
[dependency governance policy](AGENTS.md#dependencies-and-supply-chain). Package-local
update bots are forbidden; the root policy owns every module and action update.

Specification-backed changes must follow the
[specification governance contract](AGENTS.md#design), update
the affected stable decision entries, and complete the Specification Decisions
section of the pull request template. An unresolved interpretation or stale
source pin is release-blocking; peer behavior cannot silently select policy.

Mutation testing is optional and local, not a prerequisite for ordinary
edits.

Do not add package-local workflows, permanent replacements, machine-specific
paths, bypass flags, broad mutation exclusions, or aggregate quality metrics
that hide a failing package.

## Verification

Use Go 1.27.5 for verification (`.go-version`); the public module minimum
remains Go 1.27.0. Standalone untagged tests require no sibling repositories
or services:

```bash
GOWORK=off go test ./... -count=1 -timeout=3m
```

`scripts/check.sh` runs the same checks as CI: `go vet`, `go test -race`, the
glippy lint configured in `.glippy.toml`, govulncheck and gosec. Tool versions
are pinned in `tools/go.mod`, so the Go toolchain is the only prerequisite.
Run one step with `scripts/check.sh test` (or `build`, `vet`, `lint`, `vuln`,
`gosec`). Vet and tests use the `integration` build tag, so they need
PostgreSQL, Redis and Valkey; never point them at a shared or production
service:

```bash
TEST_DATABASE_URL='postgres://control_plane_test:control_plane_test@127.0.0.1:5432/control_plane_test?sslmode=disable' \
TEST_REDIS_ADDRESS=127.0.0.1:6380 \
TEST_VALKEY_ADDRESS=127.0.0.1:6379 \
scripts/check.sh test
```

`API_BASE=<commit> scripts/check.sh api` fails on incompatible API changes
since that commit; CI runs it against the pull request's base.

CI also runs `scripts/integration-postgres.sh` (runtime, process-death and the
one-shot retention job), `scripts/disaster-recovery-postgres.sh` (which starts
its own PostgreSQL containers with Docker), `scripts/check-docs.sh` with
`scripts/test-check-docs.py`, a 10,000-iteration smoke for each of the three
API fuzz targets, and the Chromium browser suite in `_browser`, which needs
Node.js 24 and Playwright:

```bash
npm --prefix _browser ci --ignore-scripts --no-audit --no-fund
_browser/node_modules/.bin/playwright install chromium
npm --prefix _browser run check:browser
npm --prefix _browser run test:browser
```

The cheap `bash scripts/check-docs.sh --local` route retains structure, text
and link refusals without running Go.

Normal Go tests run saved fuzz seeds, not active exploration. Select one
changed target for a two-second active run:

```bash
GOWORK=off go test ./apihttp -run '^$' -fuzz '^FuzzCommandHandlerFailsClosed$' -fuzztime=2s -timeout=2m
```

`scripts/benchmarks.sh` runs the allocation-budget benchmarks; CI does not.
glippy accepts the existing findings recorded in `.glippy-baseline.json`; new
findings fail. Fix a finding, or suppress it inline with
`//glippy:ignore <rule> <reason>`. Secret scanning runs gitleaks with
`.gitleaks.toml`:

```bash
GOWORK=off go tool -modfile=tools/go.mod gitleaks git --config=.gitleaks.toml --redact --no-banner .
```

Reviewed false positives go in `.gitleaksignore` as exact finding
fingerprints. See the [release guide](docs/releasing.md) for release checks.
Report unavailable or failed checks honestly.

## Adding A Module

Follow [repository structure policy](AGENTS.md#repository-structure). New modules
require an explicit purpose, ownership boundary, dependency review, full
quality gates, documentation, changelog, license, security policy and
compatibility plan.
