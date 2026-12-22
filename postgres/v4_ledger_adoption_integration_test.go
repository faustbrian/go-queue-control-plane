//go:build integration

package postgres_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"

	migrations "github.com/faustbrian/go-migrations/v5"
	controlpostgres "github.com/faustbrian/go-queue-control-plane/v7/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// v4LedgerDDL is the public.migrations table go-migrations v4.0.0 creates
// before it records history.
const v4LedgerDDL = `CREATE TABLE public.migrations (
    version bigint PRIMARY KEY CHECK (version > 0),
    kind text NOT NULL CHECK (kind IN ('migration', 'baseline')),
    name text NOT NULL CHECK (name <> ''),
    checksum text NOT NULL CHECK (checksum ~ '^sha256:[0-9a-f]{64}$'),
    started_at timestamptz NOT NULL,
    finished_at timestamptz NULL,
    execution_time_ms bigint NOT NULL DEFAULT 0 CHECK (execution_time_ms >= 0),
    dirty boolean NOT NULL,
    engine text NOT NULL,
    engine_version text NOT NULL,
    CHECK ((dirty AND finished_at IS NULL) OR (NOT dirty AND finished_at IS NOT NULL))
)`

// v4LedgerRows are the rows a go-migrations v4.0.0 runner recorded when it
// applied the published v6.0.2 MigrationSource to an empty database.
var v4LedgerRows = []struct {
	version  int64
	name     string
	checksum string
}{
	{1, "control_plane", "sha256:3b1fbf69322ecab2547744d506d2da2e7631efa033b33ca08f9841200d63d22b"},
	{2, "command_outcomes", "sha256:e9aa64d3f2cc5fc35a42f80e4629bb572af1bfb09229f28f6cfa35a481f1b2b6"},
	{3, "command_identifiers", "sha256:4f7d1b727ce3b19f694910cec06a4a56ed668bf91351347c7da228775a6eeccf"},
	{4, "sensitive_access_audit", "sha256:cde3cc2119e69e141730ef9f57e3570afc40e4aae744283eb00a42c547912e62"},
	{5, "command_lifecycle", "sha256:4d82a4e3a241d397fe2c8c7e42cd3f1ee03b0f6b59f73df258d41610327418af"},
	{6, "command_deadlines", "sha256:5a7c62ecbc6329d847a572223a8a51950cc2cd9e61e848ec6869cfa2d599f49f"},
	{7, "authentication_method", "sha256:e3263fa58af24deff3ed4fe45f3d44f2e1d7b6e14018fd634dbf062a37dfb533"},
	{8, "capability_snapshots", "sha256:577223bcfa465e16c852e3b38f97ffd0ace88ed0c928453f4241569f744f1ab1"},
	{9, "ulid_command_identifiers", "sha256:cf34bfdb9035f38560c6a3154f49609f94051a06c18d5bf8f7f1a07319a733e4"},
}

// A database a go-migrations v4 runner migrated must look fully applied to the
// v5 runner: nothing pending, nothing applied, the recorded history untouched
// and every leased session released.
func TestGoMigrationsV5AdoptsV4Ledger(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool := openEmptyMigrationDatabase(ctx, t)

	source, err := controlpostgres.MigrationSource()
	if err != nil {
		t.Fatalf("MigrationSource() error = %v", err)
	}
	history, err := source.Load(ctx)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(history) != len(v4LedgerRows) {
		t.Fatalf("Load() has %d migrations, want %d", len(history), len(v4LedgerRows))
	}
	for index, migration := range history {
		row := v4LedgerRows[index]
		if int64(migration.Version()) != row.version || migration.Name() != row.name || migration.Checksum().String() != row.checksum {
			t.Fatalf("migration %d = %d_%s %s, want the v4-recorded %d_%s %s", index,
				migration.Version(), migration.Name(), migration.Checksum(), row.version, row.name, row.checksum)
		}
		if _, err := pool.Exec(ctx, migration.UpSQL()); err != nil {
			t.Fatalf("apply migration %d: %v", migration.Version(), err)
		}
	}
	if _, err := pool.Exec(ctx, v4LedgerDDL); err != nil {
		t.Fatalf("create v4 ledger: %v", err)
	}
	started := time.Date(2026, time.December, 22, 3, 0, 0, 0, time.UTC)
	for _, row := range v4LedgerRows {
		if _, err := pool.Exec(ctx, `INSERT INTO public.migrations
			(version, kind, name, checksum, started_at, finished_at, execution_time_ms, dirty, engine, engine_version)
			VALUES ($1, 'migration', $2, $3, $4, $5, 5, false, 'postgres', 'v1')`,
			row.version, row.name, row.checksum, started, started.Add(5*time.Millisecond)); err != nil {
			t.Fatalf("seed v4 ledger row %d: %v", row.version, err)
		}
	}
	before := readMigrationLedger(ctx, t, pool)

	runner, err := controlpostgres.NewMigrationRunner(pool)
	if err != nil {
		t.Fatalf("NewMigrationRunner() error = %v", err)
	}
	plan, err := runner.Plan(ctx)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}
	if steps := plan.Steps(); len(steps) != 0 {
		t.Fatalf("Plan() has %d pending steps, want none", len(steps))
	}
	status, err := runner.Status(ctx)
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	if entries := status.Entries(); len(entries) != len(v4LedgerRows) {
		t.Fatalf("Status() has %d entries, want %d", len(entries), len(v4LedgerRows))
	}
	for _, entry := range status.Entries() {
		if entry.State() != migrations.StateApplied {
			t.Errorf("Status() version %d state = %v, want applied", entry.Version(), entry.State())
		}
	}
	result, err := runner.Up(ctx)
	if err != nil {
		t.Fatalf("Up() error = %v", err)
	}
	if records := result.Records(); len(records) != 0 {
		t.Fatalf("Up() applied %d migrations, want none", len(records))
	}
	if after := readMigrationLedger(ctx, t, pool); after != before {
		t.Fatalf("ledger changed:\nbefore %s\nafter  %s", before, after)
	}
	if leased := pool.Stat().AcquiredConns(); leased != 0 {
		t.Fatalf("%d pool connections still leased after the runner finished", leased)
	}
}

func readMigrationLedger(ctx context.Context, t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var ledger string
	if err := pool.QueryRow(ctx, `SELECT string_agg(row(version, kind, name, checksum, started_at,
		finished_at, execution_time_ms, dirty, engine, engine_version)::text, ';' ORDER BY version)
		FROM public.migrations`).Scan(&ledger); err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	return ledger
}

// openEmptyMigrationDatabase returns a pool on a new empty database, because
// the go-migrations ledger is always public.migrations.
func openEmptyMigrationDatabase(ctx context.Context, t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("TEST_DATABASE_URL is required for integration tests")
	}
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open admin pool: %v", err)
	}
	t.Cleanup(admin.Close)
	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	name := "queue_control_v4_ledger_" + hex.EncodeToString(suffix)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
			t.Errorf("drop database: %v", err)
		}
	})
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse pool config: %v", err)
	}
	config.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}
