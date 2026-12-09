//go:build integration

package test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/vlkaz20/gostforpost/internal/config"
	"github.com/vlkaz20/gostforpost/internal/gost"
	"github.com/vlkaz20/gostforpost/internal/schema"
)

// Run with:
//
//	GOST_TEST_DSN="postgres://user:pass@host:5432/testdb" go test -tags=integration ./test/...
func TestSmokeInitExecTop(t *testing.T) {
	dsn := os.Getenv("GOST_TEST_DSN")
	if dsn == "" {
		t.Skip("GOST_TEST_DSN not set")
	}
	ctx := context.Background()

	// 1) init
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	if _, err := pool.Exec(ctx, "DROP TABLE IF EXISTS query_execution_log CASCADE"); err != nil {
		t.Fatalf("drop old schema: %v", err)
	}

	if _, err := pool.Exec(ctx, schema.SQL); err != nil {
		t.Fatalf("apply schema: %v", err)
	}
	if _, err := pool.Exec(ctx, "TRUNCATE query_execution_log"); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	// 2) exec through a traced pool with a dedicated non-traced pool for store
	poolB, err := config.Open(ctx, dsn, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer poolB.Close()

	store := gost.NewStore(poolB)
	tracer := gost.NewTracer(store, gost.TracerOptions{SlowMs: 50, LogErrors: true})

	poolA, err := config.Open(ctx, dsn, tracer)
	if err != nil {
		t.Fatal(err)
	}
	defer poolA.Close()

	// 200ms sleep → definitely above threshold
	if _, err := poolA.Exec(ctx, "SELECT pg_sleep(0.2)"); err != nil {
		t.Fatal(err)
	}

	// The tracer fires synchronously inside Exec; give it a moment just in case.
	time.Sleep(50 * time.Millisecond)

	var cnt int
	if err := poolB.QueryRow(ctx,
		"SELECT count(*) FROM query_execution_log").Scan(&cnt); err != nil {
		t.Fatal(err)
	}
	if cnt == 0 {
		t.Fatal("expected at least one logged row")
	}

	// 3) top
	var (
		hash  string
		calls int
		maxMs float64
	)
	err = poolB.QueryRow(ctx, `
		SELECT query_hash, calls, max_ms FROM (
			SELECT query_hash, COUNT(*) AS calls,
			       MAX(duration_ms) AS max_ms
			FROM query_execution_log
			WHERE status = 'ok'
			  AND started_at >= now() - interval '1h'
			GROUP BY query_hash
			ORDER BY max_ms DESC
			LIMIT 1
		) s
	`).Scan(&hash, &calls, &maxMs)
	if err != nil {
		t.Fatalf("top query: %v", err)
	}
	if len(hash) != 64 {
		t.Fatalf("expected 64-char hash, got %q", hash)
	}
	if maxMs < 150 {
		t.Fatalf("expected max_ms >= 150, got %v", maxMs)
	}
}

func TestSmokeLogsExecutionError(t *testing.T) {
	dsn := os.Getenv("GOST_TEST_DSN")
	if dsn == "" {
		t.Skip("GOST_TEST_DSN not set")
	}

	ctx := context.Background()

	poolB, err := config.Open(ctx, dsn, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer poolB.Close()

	if _, err := poolB.Exec(ctx, "DROP TABLE IF EXISTS query_execution_log CASCADE"); err != nil {
		t.Fatalf("drop old schema: %v", err)
	}

	if _, err := poolB.Exec(ctx, schema.SQL); err != nil {
		t.Fatalf("apply schema: %v", err)
	}
	if _, err := poolB.Exec(ctx, "TRUNCATE query_execution_log"); err != nil {
		t.Fatal(err)
	}

	store := gost.NewStore(poolB)
	tracer := gost.NewTracer(store, gost.TracerOptions{
		LogErrors: true,
	})

	poolA, err := config.Open(ctx, dsn, tracer)
	if err != nil {
		t.Fatal(err)
	}
	defer poolA.Close()

	query := "SELECT 1/0"

	_, execErr := poolA.Exec(ctx, query)
	if execErr == nil {
		t.Fatal("expected division by zero error")
	}

	var (
		status       string
		sqlstate     string
		errorMessage string
	)

	err = poolB.QueryRow(ctx, `
		SELECT status, sqlstate, error_message
		FROM query_execution_log
		WHERE query_hash = $1
		ORDER BY started_at DESC
		LIMIT 1
	`, gost.MaskHash(query)).Scan(
		&status,
		&sqlstate,
		&errorMessage,
	)
	if err != nil {
		t.Fatalf("error log not found: %v", err)
	}

	if status != "error" {
		t.Errorf("expected status=error, got %q", status)
	}

	if sqlstate != "22012" {
		t.Errorf("expected SQLSTATE 22012, got %q", sqlstate)
	}

	if errorMessage == "" {
		t.Error("expected non-empty error message")
	}
}

func TestSmokeDoesNotLogQueryTextByDefault(t *testing.T) {
	dsn := os.Getenv("GOST_TEST_DSN")
	if dsn == "" {
		t.Skip("GOST_TEST_DSN not set")
	}

	ctx := context.Background()

	poolB, err := config.Open(ctx, dsn, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer poolB.Close()

	if _, err := poolB.Exec(ctx, "DROP TABLE IF EXISTS query_execution_log CASCADE"); err != nil {
		t.Fatalf("drop old schema: %v", err)
	}

	if _, err := poolB.Exec(ctx, schema.SQL); err != nil {
		t.Fatalf("apply schema: %v", err)
	}
	if _, err := poolB.Exec(ctx, "TRUNCATE query_execution_log"); err != nil {
		t.Fatal(err)
	}

	store := gost.NewStore(poolB)
	tracer := gost.NewTracer(store, gost.TracerOptions{
		LogText: false,
	})

	poolA, err := config.Open(ctx, dsn, tracer)
	if err != nil {
		t.Fatal(err)
	}
	defer poolA.Close()

	query := "SELECT 987654321 /* gost_log_text_disabled_test */"

	if _, err := poolA.Exec(ctx, query); err != nil {
		t.Fatalf("query execution failed: %v", err)
	}

	var (
		queryText *string
		queryHash *string
	)

	err = poolB.QueryRow(ctx, `
		SELECT query_text, query_hash
		FROM query_execution_log
		WHERE query_hash = $1
		ORDER BY started_at DESC
		LIMIT 1
	`, gost.MaskHash(query)).Scan(
		&queryText,
		&queryHash,
	)
	if err != nil {
		t.Fatalf("query log not found: %v", err)
	}

	if queryText != nil {
		t.Errorf("expected query_text IS NULL, got %q", *queryText)
	}

	if queryHash == nil || *queryHash == "" {
		t.Error("expected query_hash to be NOT NULL")
	}
}
