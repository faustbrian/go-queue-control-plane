# Compatibility Policy

Each releasable directory is an independent Go module and follows semantic
versioning. Tags use `<module-directory>/v<version>`.

Before `v1`, minor releases MAY contain reviewed breaking changes, but every
break MUST be documented with migration guidance. Patch releases MUST remain
backward compatible. At and after `v1`, incompatible exported API or documented
behavior changes require a new major version.

Compatibility includes exported Go APIs, error classification, serialization,
protocol behavior, persistence schemas, environment variables, command output,
resource ownership, ordering, retry/idempotency semantics, and documented
defaults. A compile-compatible change can still be behaviorally breaking.

Specification-backed modules MUST NOT diverge from their declared standards.
Ambiguities require documented decisions and stable tests. Deprecated APIs
follow [`DEPRECATION.md`](DEPRECATION.md).

## Queue control plane v7 migration

The current major is `github.com/faustbrian/go-queue-control-plane/v7`. Move all
control-plane imports together to `/v7`, move go-migrations to `/v5` and
go-authorization to `/v5` with them. These exported APIs now name the v5
dependency types:

- `postgres.MigrationSource()` returns a go-migrations v5 `migrations.Source`.
- `authz.DecisionMaker.Decide` takes an Authorization v5
  `authorization.Request` and returns an `authorization.Decision`, and
  `authz.New` takes that `DecisionMaker` and an Authorization v5
  `authorization.SubjectKind`.
- `server.NewStaticAccess` takes Authorization v5 `acl.Entry` values, and
  `server.LoadStaticAccess` and `server.LoadStaticAccessFile` build them.

go-migrations v5 drives PostgreSQL through pgx, so build the migration backend
from a dedicated `*pgxpool.Pool` instead of a `*sql.DB`:

```go
// v6, go-migrations v4
backend, err := migrationpostgres.New(database) // database is a *sql.DB

// v7, go-migrations v5
backend, err := migrationpostgres.New(pool) // pool is a *pgxpool.Pool
```

The runner releases every session it leases before it returns; close the pool
after that. SQL history, versions, names and checksums are unchanged, so a
database a v6 deployment migrated with go-migrations v4 needs no ledger work:
the v5 runner finds every migration applied and changes nothing.

## Queue control plane v6 migration

Version 6 selected `github.com/faustbrian/go-queue-control-plane/v6`. Move all
control-plane imports together to `/v6` and move go-authentication to `/v3`,
go-authorization to `/v4` and go-identifier to `/v2` with them: the server
options take Authentication v3 `apikey.Entry` values and Authorization v4
`acl.Entry` values. Persistence, SQL, migrations, HTTP API versions and
command identifiers are unchanged. Identifier v2 reports entropy failures as
`identifier.ErrEntropy` without the reader's cause. The deprecated top-level
`kubernetes` package is removed; import `adapters/kubernetes`.

Custom journals must implement `MarkDispatched` and `MarkAcknowledged` on
`control.Journal`; `LifecycleJournal` no longer exists. Custom dispatchers
implement `DispatchResult` and report a terminal `DispatchOutcome`, including
its completion time; the error-only `Dispatch` contract, `ResultDispatcher`
and `dataplane.ErrCommandNotAcknowledged` are removed.

## Queue control plane v5 migration

Version 5 selected `github.com/faustbrian/go-queue-control-plane/v5`. Move all
control-plane imports together to `/v5`; published v4 remains a distinct
nominal Go API.

V5 adopts Queue v2, PostgreSQL v3, Migrations v4 and Telemetry v4.
`postgres.NewRuntime` is the single persistence constructor and takes a
`*github.com/faustbrian/go-postgres/v3.Pool`; `NewRuntimeWithPool` and the v1
pool path are removed. `postgres.MigrationSource` returns a
`go-migrations/v4.Source` with unchanged SQL, versions, names and checksums;
`postgres.NewMigrationRunner` is removed, and the server no longer migrates.
Apply the source through the deploying application's runner. Setting the
removed `QUEUE_CONTROL_MIGRATE_ONLY` or `QUEUE_CONTROL_RUN_MIGRATIONS`
variable now stops startup with exit status 1. Databases migrated by earlier
servers keep their history in go-migrations v2's `public.go_schema_migrations`;
stop all earlier servers and complete the
[ledger name upgrade](https://github.com/faustbrian/go-migrations/blob/v4.0.0/docs/operations.md#ledger-name-upgrade) before the first v4 run. The HTTP instrumentation scope
is `github.com/faustbrian/go-telemetry/v4/instrumentation/nethttp`.

## Queue control plane v4 migration

V4 moved all control-plane imports to `/v4`.

Registry capacity refusals still contribute to the exact global count. Tenant
rejection detail is now retained only for tenants with successfully registered
workers. `RegistrySnapshot.RejectedKnown` and HTTP `rejected_known` distinguish
exact zero from unavailable detail. Unknown tenants return zero with false
knowledge; remote status providers that expose no rejection accounting must
also report false. Update custom providers and consumers to propagate the flag.
There is no eviction or unregister API; registered identities remain retained.

Retention seconds are admitted within one hour to ten years before Duration
conversion. PostgreSQL journal completion receives a five-second core budget,
or the earlier deadline of the context actually passed to it. Service still
intentionally detaches canceled pre-dispatch requests to persist their terminal
outcome. Rollback owns a separate five-second budget; borrowed driver calls
remain cooperative, so this is not a forced five-second end-to-end guarantee.
SQL schemas, audit encodings and management protocol versions are unchanged.

## Queue control plane v3 migration on main

Published v3.0.0 uses `github.com/faustbrian/go-queue-control-plane/v3`.
Later changes on main are not automatically included in that release; confirm
the desired version in
[Releases](https://github.com/faustbrian/go-queue-control-plane/releases).
Move all control-plane imports together with Authentication
imports to `github.com/faustbrian/go-authentication/v2`, including the canonical
`adapters/http` and `apikey` packages. Public static-access and administrative
handler signatures use those v2 nominal types. Do not mix v1 Authentication
credentials, principals, challenges or extractors into this composition.

Authentication v2 enforces finite principal and static-credential admission;
oversized identities or keys are refused rather than truncated. Review startup
access documents before adoption. Anonymous health probes remain explicit;
administrative permissions still require authenticated tenant-scoped identity.

Queue v1.1.3 retains management protocol major 1. Authorization's core ACL,
Migrations v2 and Telemetry v2 retain their selected module majors.
This migration does not change embedded SQL, schema history, HTTP endpoint
versions, command names, caller resource ownership or persistence formats.
The source remains at the repository root on main; there are no major-specific
source directories or branches.

## PostgreSQL v2 pool adoption on main

The next v3 minor source adds `postgres.NewRuntimeWithPool` accepting
`*github.com/faustbrian/go-postgres/v2.Pool`. `postgres.NewRuntime` retains its
existing PostgreSQL v1 signature, as do the legacy journal collaborators.
Both entrypoints share native pgx persistence wiring; neither takes ownership
of the caller's pool. Readiness uses the corresponding pool's bounded ping.

The server and retention CLI now acquire PostgreSQL v2.0.0 pools with explicit
`StartupPing`, preserving startup connectivity checks. Their application-owned
resolver checks cancellation before `pgxpool.ParseConfig`; PostgreSQL v2
preparation checks it again after the resolver returns. Native
environment and filesystem acquisition during parsing remains synchronous and
cannot be preempted by context cancellation. PostgreSQL v2 supplies finite DSN
and native-config admission and bounds cooperative preparation, connectivity,
readiness and shutdown. Oversized configuration is refused, not truncated.

Applications adopting the new entrypoint must also supply their own
`ResolveDSN` when constructing PostgreSQL v2 pools and select `StartupPing`
when startup connectivity is required. The v2 default is lazy. Existing v1
pool callers need not migrate. Embedded SQL, schema history, migration
identities, recovery operations and persistence formats remain unchanged.
This source change alone is not a published control-plane release.

## Queue control plane v2 migration

Release `v2.0.1` is published and receives no further releases. It retains the v2.0.0 nominal
migration and adopts Queue v1.1.2's management HTTP redirect protection.
Use the root module `github.com/faustbrian/go-queue-control-plane/v2` and add
`/v2` to all control-plane package imports. The source remains at the repository
root on main; there is no version-specific directory or branch.

`postgres.MigrationSource` now returns `go-migrations/v2.Source`, and
`postgres.NewMigrationRunner` returns `*go-migrations/v2.Runner`. Update direct
Migrations imports, result types, and interfaces used with these helpers to
`github.com/faustbrian/go-migrations/v2`. V1 and v2 nominal types and sentinel
error values are distinct; do not mix them in one helper composition.

The database pool remains caller-owned. The CLI still closes the pool it
opens. Migration acquisition or unlock uncertainty now discards its physical
session, and default migration errors redact private driver data. Explicit
30-second lock and five-minute statement timeouts remain. The v2 producer also
supplies finite operation and cleanup budgets.

Embedded SQL bytes, migration versions, checksums, PostgreSQL ledger formats,
HTTP protocol, and command names remain unchanged; adopting this module major
does not require resetting or replaying an existing schema history. Other
collaborator imports, including Authentication, Authorization, Identifier,
PostgreSQL, Queue, and Telemetry, retain their selected major versions.
