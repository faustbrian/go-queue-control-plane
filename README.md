# queue-control-plane

[![CI](https://github.com/faustbrian/go-queue-control-plane/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/faustbrian/go-queue-control-plane/actions/workflows/ci.yml)
[![CodeQL](https://img.shields.io/badge/CodeQL-required-blue)](https://github.com/faustbrian/go-queue-control-plane/actions/workflows/ci.yml)
[![Documentation](https://img.shields.io/badge/docs-structural_checks_in_CI-blue)](docs/)
[![Go Reference](https://pkg.go.dev/badge/github.com/faustbrian/go-queue-control-plane/v7.svg)](https://pkg.go.dev/github.com/faustbrian/go-queue-control-plane/v7)
[![Release](https://img.shields.io/github/v/release/faustbrian/go-queue-control-plane?sort=semver)](https://github.com/faustbrian/go-queue-control-plane/releases)
[![Go](https://img.shields.io/badge/go-1.27.0-00ADD8?logo=go)](https://go.dev/)
[![License](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

`queue-control-plane` is the administrative control plane for
[`queue`](https://pkg.go.dev/github.com/faustbrian/go-queue). It provides durable,
tenant-scoped commands, desired state, audit history, an HTTP API, an
administrative CLI, and an optional narrow Kubernetes Deployment adapter.

See [Releases](https://github.com/faustbrian/go-queue-control-plane/releases)
for the latest published version. A backend-neutral adapter maps
tenant-scoped commands and acknowledgements through published `queue`
management contracts. The optional tenant management document now enables the
authenticated status, command, and record transport; endpoints supply the
managed root `queue` as their native lifecycle controller and a native
`management.RecordReader` for failure workflows.
Kubernetes scale commands work only when the canonical
`adapters/kubernetes` integration is configured.
Redis Streams and Valkey Streams workers can publish native worker and queue
status through the same `queue` management HTTP handler. Managed queues can
also consume durable desired state through the typed client. See
[Current capability status](docs/compatibility.md) before evaluating a rollout.

## Install

The current major is `/v7`. It moves to Migrations v5 and Authorization v5
alongside Authentication v3, Identifier v2, Queue v2, PostgreSQL v3 and
Telemetry v4; see the
[v7 migration guide](COMPATIBILITY.md#queue-control-plane-v7-migration):

```sh
go get github.com/faustbrian/go-queue-control-plane/v7@v7.0.0
go install github.com/faustbrian/go-queue-control-plane/v7/cmd/queue-control-plane@v7.0.0
go install github.com/faustbrian/go-queue-control-plane/v7/cmd/queue-control@v7.0.0
```

Earlier majors remain published at their own module paths but receive no
further releases; only the latest major receives security fixes.

The Go-installed server does not carry the release pipeline's commit and build
time metadata, so its `/version` response uses the development build identity.
The public `v2.0.1` assets are source-only, not deployable binaries or images;
see the [release process](docs/releasing.md) for their provenance scope.

## Five-minute local start

Prerequisites: Go 1.27.0 or newer and an empty PostgreSQL database reachable
through `DATABASE_URL`. The installed `queue-control-plane` and `queue-control`
binaries must be on `PATH`.

Create `/tmp/queue-control-access.json` outside version control:

```json
{
  "keys": [
    {"id": "local-cli", "key": "replace-this-secret", "subject": "operator-1"}
  ],
  "acl": [
    {
      "id": "view-audit",
      "subject": "operator-1",
      "tenant": "tenant-1",
      "action": "audit_view",
      "resource_type": "workload",
      "resource_id": "audit",
      "effect": "allow"
    }
  ]
}
```

Apply the embedded schema with a go-migrations v5 runner owned by your
application, for example:

```go
// pool is a dedicated *pgxpool.Pool for the migration job, for example
// pgxpool.New(ctx, dsn) or Raw() of a go-postgres pool.
source, err := controlpostgres.MigrationSource()
if err != nil {
	return err
}
backend, err := migrationpostgres.New(pool) // go-migrations/v5/postgres
if err != nil {
	return err
}
runner, err := migrations.NewRunner(source, backend)
if err != nil {
	return err
}
if _, err := runner.Up(ctx); err != nil {
	return err
}
```

The runner releases every session it leases before `Up` returns; close the
pool only after that.

Then start the API:

```sh
export DATABASE_URL='postgres://user:password@localhost/control_plane?sslmode=disable'
export QUEUE_CONTROL_ACCESS_FILE=/tmp/queue-control-access.json
queue-control-plane
```

In another shell, verify the public probes and authenticated CLI:

```sh
curl --fail http://localhost:8080/health/live
curl --fail http://localhost:8080/health/ready

export QUEUE_CONTROL_URL=http://localhost:8080
export QUEUE_CONTROL_KEY_ID=local-cli
export QUEUE_CONTROL_KEY=replace-this-secret
queue-control audit list --tenant tenant-1
```

Do not commit the local access document. For production, inject it from a
secret volume and apply the schema through the deploying application's
migration runner before starting serving replicas.

## Documentation

- [Architecture and trust boundaries](docs/architecture.md)
- [HTTP API reference](docs/api.md)
- [CLI reference](docs/cli.md)
- [Compiler-checked desired-state client example](client/desired_state_example_test.go)
- [Embedded web UI guide](docs/ui.md)
- [Deployment and configuration](docs/deployment.md)
- [Compatibility and current capability status](docs/compatibility.md)
- [Hardening evidence and release gates](docs/hardening.md)
- [Security and privacy](docs/security.md)
- [Operations, retention, backup, and incidents](docs/operations.md)
- [Performance and load benchmarks](docs/performance.md)
- [Kubernetes, HPA, and KEDA](docs/kubernetes.md)
- [Laravel Horizon migration matrix](docs/horizon-migration.md)
- [Troubleshooting and FAQ](docs/faq.md)
- [Release process](docs/releasing.md)
- [Support](SUPPORT.md)
- [Security reporting](SECURITY.md)
- [Changelog](CHANGELOG.md)

## Development

For standalone untagged tests:

```sh
GOWORK=off go test ./... -count=1 -timeout=3m
```

`scripts/check.sh` runs the same checks as CI, including the
`integration`-tagged tests, which need PostgreSQL, Redis and Valkey through
`TEST_DATABASE_URL`, `TEST_REDIS_ADDRESS` and `TEST_VALKEY_ADDRESS`; CI
provides all three. See [CONTRIBUTING.md](CONTRIBUTING.md) for focused
fuzzing, disaster recovery, browser tests and fixture requirements.

The same server image supports a separate bounded retention-only Job. See [Deployment and configuration](docs/deployment.md) for
their strict inputs and failure semantics. Retention verifies and advances the
audit anchor before removing unreferenced old terminal commands; active and
current desired-state commands remain durable.

The API, typed client, and CLI expose newest-first tenant command history with
bounded opaque-cursor pagination in addition to point lookup by idempotency
key.

Full qualification compares the exported Go module surface with the reviewed
API baseline.

## License

This project is licensed under the [MIT License](LICENSE).

Continue with the [documentation index](docs/README.md).
