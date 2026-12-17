package gost

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

// SchemaSQL creates query_execution_log and its indexes (idempotent).
//
//go:embed sql/schema.sql
var SchemaSQL string

// FunctionsSQL creates the gost_* report functions (idempotent, replaces
// older versions).
//
//go:embed sql/functions.sql
var FunctionsSQL string

// Execer is satisfied by *pgxpool.Pool, *pgx.Conn and pgx.Tx.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Install creates the log table and the report functions. It is idempotent
// and safe to call on every application start; for strict control over DDL
// apply SchemaSQL and FunctionsSQL from your migration tool instead.
func Install(ctx context.Context, db Execer) error {
	if _, err := db.Exec(ctx, SchemaSQL); err != nil {
		return fmt.Errorf("gost: apply schema: %w", err)
	}
	if _, err := db.Exec(ctx, FunctionsSQL); err != nil {
		return fmt.Errorf("gost: apply functions: %w", err)
	}
	return nil
}
