package postgres

import (
	"context"

	migrations "github.com/faustbrian/go-migrations/v5"
	migrationpostgres "github.com/faustbrian/go-migrations/v5/postgres"
	gopostgres "github.com/faustbrian/go-postgres/v3"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewMigrationRunner composes the embedded source with a go-migrations v5
// runner over a caller-owned pgx pool the way a deploying application does,
// for database tests only. The runner releases every session it leases before
// returning, so the caller can close pool afterwards.
func NewMigrationRunner(pool *pgxpool.Pool) (*migrations.Runner, error) {
	source, err := MigrationSource()
	if err != nil {
		return nil, err
	}
	backend, err := migrationpostgres.New(pool)
	if err != nil {
		return nil, err
	}

	return migrations.NewRunner(source, backend)
}

// DatabaseTestPoolConfig is the database-test pool configuration: go-postgres v3
// requires an explicit resolver, and tests want startup connectivity checked.
func DatabaseTestPoolConfig(dsn string) gopostgres.Config {
	return gopostgres.Config{
		DSN:           dsn,
		StartupPolicy: gopostgres.StartupPing,
		ResolveDSN: func(ctx context.Context, dsn string) (*gopostgres.PoolConfig, error) {
			if ctx.Err() != nil {
				return nil, context.Cause(ctx)
			}
			return pgxpool.ParseConfig(dsn)
		},
	}
}
