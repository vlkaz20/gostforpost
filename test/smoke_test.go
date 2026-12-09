//go:build integration

package test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/vlkaz20/gostforpost/gost"
	"github.com/vlkaz20/gostforpost/internal/config"
	"github.com/vlkaz20/gostforpost/internal/report"
	"github.com/vlkaz20/gostforpost/internal/schema"
)

func flush(t *testing.T, s *gost.Store) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Close(ctx); err != nil {
		t.Fatalf("flush log store: %v", err)
	}
}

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
	tracer := gost.NewTracer(store, gost.TracerOptions{})

	poolA, err := config.Open(ctx, dsn, tracer)
	if err != nil {
		t.Fatal(err)
	}
	defer poolA.Close()

	// 200ms sleep → definitely above threshold
	if _, err := poolA.Exec(ctx, "SELECT pg_sleep(0.2)"); err != nil {
		t.Fatal(err)
	}

	// Records are written by a background goroutine; Close waits for the queue.
	flush(t, store)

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
	tracer := gost.NewTracer(store, gost.TracerOptions{})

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
	flush(t, store)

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
	tracer := gost.NewTracer(store, gost.TracerOptions{LogText: false})

	poolA, err := config.Open(ctx, dsn, tracer)
	if err != nil {
		t.Fatal(err)
	}
	defer poolA.Close()

	query := "SELECT 987654321 /* gost_log_text_disabled_test */"

	if _, err := poolA.Exec(ctx, query); err != nil {
		t.Fatalf("query execution failed: %v", err)
	}
	flush(t, store)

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

// Regression: the server puts offending values into error messages; they must
// not reach the log unless text logging is explicitly enabled.
func TestSmokeErrorMessageDoesNotLeakValues(t *testing.T) {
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
		t.Fatal(err)
	}
	if _, err := poolB.Exec(ctx, schema.SQL); err != nil {
		t.Fatal(err)
	}

	store := gost.NewStore(poolB)
	poolA, err := config.Open(ctx, dsn, gost.NewTracer(store, gost.TracerOptions{}))
	if err != nil {
		t.Fatal(err)
	}
	defer poolA.Close()

	if _, err := poolA.Exec(ctx, "SELECT 'secret-pin-1234'::int"); err == nil {
		t.Fatal("expected invalid input syntax error")
	}
	flush(t, store)

	var msg string
	if err := poolB.QueryRow(ctx, "SELECT error_message FROM query_execution_log").Scan(&msg); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(msg, "secret-pin-1234") {
		t.Fatalf("value leaked into error_message: %q", msg)
	}
}

func resetSchema(t *testing.T, ctx context.Context, dsn string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	for _, q := range []string{"DROP TABLE IF EXISTS query_execution_log CASCADE", schema.SQL, schema.FunctionsSQL} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}
	return pool
}

// Regression: numeric columns (ROUND(...), SUM(bigint)) used to print as
// "{30173 -2 false finite true}".
func TestSmokeReportRendersNumeric(t *testing.T) {
	dsn := os.Getenv("GOST_TEST_DSN")
	if dsn == "" {
		t.Skip("GOST_TEST_DSN not set")
	}
	ctx := context.Background()
	pool := resetSchema(t, ctx, dsn)

	rows, err := pool.Query(ctx, "SELECT ROUND(301.7289::numeric, 2) AS ms, SUM(g)::numeric AS n FROM generate_series(1, 4) g")
	if err != nil {
		t.Fatal(err)
	}
	_, data, _, err := report.RowsToTable(rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 1 || data[0][0] != "301.73" || data[0][1] != "10" {
		t.Fatalf("unexpected rendering: %v", data)
	}
}

func TestSmokeReportFunctions(t *testing.T) {
	dsn := os.Getenv("GOST_TEST_DSN")
	if dsn == "" {
		t.Skip("GOST_TEST_DSN not set")
	}
	ctx := context.Background()
	pool := resetSchema(t, ctx, dsn)

	_, err := pool.Exec(ctx, `
		INSERT INTO query_execution_log
		    (query_hash, query_text, user_name, application_name, started_at, duration_ms, rows_affected, status, sqlstate, error_message)
		VALUES
		    ('h1', 'SELECT 1', 'app_user', 'shop-api', now() - interval '10 min', 10,  1,    'ok',    NULL,    NULL),
		    ('h1', 'SELECT 1', 'app_user', 'shop-api', now() - interval '20 min', 30,  1,    'ok',    NULL,    NULL),
		    ('h2', NULL,       'app_user', 'shop-api', now() - interval '30 min', 500, 50,   'ok',    NULL,    NULL),
		    ('h3', 'INSERT x', 'app_user', 'shop-api', now() - interval '40 min', 3,   NULL, 'error', '23505', 'duplicate key'),
		    ('h4', 'SELEC 1',  'analyst',  'psql',     now() - interval '50 min', 1,   NULL, 'error', '42601', 'syntax error'),
		    ('h5', 'old',      'app_user', 'shop-api', now() - interval '3 days', 1,   1,    'ok',    NULL,    NULL)`)
	if err != nil {
		t.Fatal(err)
	}

	// top: default window is one day, so the 3-day-old row is excluded; slowest total first.
	var hash string
	var calls, errs int64
	err = pool.QueryRow(ctx, `SELECT query_hash, calls, errors FROM gost_top_queries() ORDER BY total_ms DESC LIMIT 1`).Scan(&hash, &calls, &errs)
	if err != nil || hash != "h2" || calls != 1 {
		t.Fatalf("top: got %q calls=%d err=%v", hash, calls, err)
	}
	var n int
	pool.QueryRow(ctx, `SELECT count(*) FROM gost_top_queries()`).Scan(&n)
	if n != 4 {
		t.Fatalf("top must see 4 distinct statements in the last day, got %d", n)
	}
	pool.QueryRow(ctx, `SELECT calls FROM gost_top_queries(p_sort => 'calls') LIMIT 1`).Scan(&calls)
	if calls != 2 {
		t.Fatalf("sort by calls must put h1 (2 calls) first, got %d", calls)
	}
	if _, err := pool.Exec(ctx, `SELECT * FROM gost_top_queries(p_sort => 'bogus')`); err == nil {
		t.Fatal("unknown sort must raise an error")
	}

	// errors grouped by user.
	var key string
	var pct float64
	err = pool.QueryRow(ctx, `SELECT group_key, error_pct FROM gost_error_stats(p_group_by => 'user') ORDER BY errors DESC, group_key LIMIT 1`).Scan(&key, &pct)
	if err != nil || key != "analyst" || pct != 100.0 {
		t.Fatalf("errors by user: key=%q pct=%v err=%v", key, pct, err)
	}

	// volume per user/application.
	var rowsTotal int64
	err = pool.QueryRow(ctx, `SELECT rows_total FROM gost_data_volume(p_user => 'app_user', p_group_by => 'app')`).Scan(&rowsTotal)
	if err != nil || rowsTotal != 52 {
		t.Fatalf("volume: rows_total=%d err=%v", rowsTotal, err)
	}

	// purge: rejects non-positive intervals, removes only old rows.
	if _, err := pool.Exec(ctx, `SELECT gost_purge(interval '0')`); err == nil {
		t.Fatal("purge with a zero interval must fail")
	}
	var deleted int64
	if err := pool.QueryRow(ctx, `SELECT gost_purge(interval '1 day')`).Scan(&deleted); err != nil || deleted != 1 {
		t.Fatalf("purge: deleted=%d err=%v", deleted, err)
	}
}
