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
