// Package migrations applies the database schema atomically at service startup.
package migrations

import (
	"context"
	_ "embed"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"strings"
)

//go:embed 001_schema.sql
var schema string

func Apply(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(367915824)"); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version integer PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	var version int
	if err = tx.QueryRow(ctx, "SELECT coalesce(max(version),0) FROM schema_migrations").Scan(&version); err != nil {
		return err
	}
	switch version {
	case 0:
		_, ddl, ok := strings.Cut(schema, "BEGIN;")
		if !ok {
			return fmt.Errorf("invalid schema header")
		}
		ddl, ok = strings.CutSuffix(strings.TrimSpace(ddl), "COMMIT;")
		if !ok {
			return fmt.Errorf("invalid schema footer")
		}
		if _, err = tx.Exec(ctx, ddl); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO schema_migrations(version) VALUES (1)"); err != nil {
			return err
		}
	case 1:
	default:
		return fmt.Errorf("unsupported schema version %d", version)
	}
	return tx.Commit(ctx)
}
