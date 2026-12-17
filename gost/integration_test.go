//go:build integration

package gost_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/vlkaz20/gostforpost/gost"
)

// Run with:
//
//	GOST_TEST_DSN="postgres://user:pass@host:5432/testdb" go test -tags=integration ./gost/
func testConfig(t *testing.T) (context.Context, *pgxpool.Config, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("GOST_TEST_DSN")
	if dsn == "" {
		t.Skip("GOST_TEST_DSN not set")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	if _, err := admin.Exec(ctx, "DROP TABLE IF EXISTS query_execution_log CASCADE"); err != nil {
		t.Fatal(err)
	}
	if err := gost.Install(ctx, admin); err != nil {
		t.Fatal(err)
	}
	if err := gost.Install(ctx, admin); err != nil { // idempotent
		t.Fatalf("second Install: %v", err)
	}
	return ctx, cfg, admin
}

func flush(t *testing.T, pool *pgxpool.Pool, s *gost.Store) {
	t.Helper()
	pool.Close()
	cctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Close(cctx); err != nil {
		t.Fatalf("flush: %v", err)
	}
}

func TestAttachLogsOKAndError(t *testing.T) {
	ctx, cfg, admin := testConfig(t)
	pool, store, err := gost.Attach(ctx, cfg, gost.AttachOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "SELECT pg_sleep(0.2)"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "SELECT 1/0"); err == nil {
		t.Fatal("expected division by zero")
	}
	if _, err := pool.Exec(ctx, "SELECT 'a' || $1::text", "secret-pin-1234"); err != nil {
		t.Fatal(err)
	}
	flush(t, pool, store)

	var ms float64
	if err := admin.QueryRow(ctx, `SELECT duration_ms FROM query_execution_log WHERE query_hash=$1 AND status='ok'`,
		gost.MaskHash("SELECT pg_sleep(0.2)")).Scan(&ms); err != nil || ms < 150 {
		t.Fatalf("slow query not logged properly: ms=%v err=%v", ms, err)
	}
	var status, sqlstate, msg string
	if err := admin.QueryRow(ctx, `SELECT status, sqlstate, error_message FROM query_execution_log WHERE query_hash=$1`,
		gost.MaskHash("SELECT 1/0")).Scan(&status, &sqlstate, &msg); err != nil {
		t.Fatal(err)
	}
	if status != "error" || sqlstate != "22012" || msg == "" {
		t.Fatalf("error row: %q %q %q", status, sqlstate, msg)
	}
	var withText int
	admin.QueryRow(ctx, `SELECT count(*) FROM query_execution_log WHERE query_text IS NOT NULL`).Scan(&withText)
	if withText != 0 {
		t.Fatalf("query text must not be stored by default, got %d rows", withText)
	}
	var leaked int
	admin.QueryRow(ctx, `SELECT count(*) FROM query_execution_log WHERE error_message LIKE '%secret%'`).Scan(&leaked)
	if leaked != 0 {
		t.Fatal("value leaked into the log")
	}
	// the log inserts themselves must not be traced
	var total int
	admin.QueryRow(ctx, `SELECT count(*) FROM query_execution_log`).Scan(&total)
	if total != 3 {
		t.Fatalf("expected exactly 3 rows (no self-logging), got %d", total)
	}
}

func TestAttachLogTextOption(t *testing.T) {
	ctx, cfg, admin := testConfig(t)
	pool, store, err := gost.Attach(ctx, cfg, gost.AttachOptions{Tracer: gost.TracerOptions{LogText: true}})
	if err != nil {
		t.Fatal(err)
	}
	pool.Exec(ctx, "SELECT 42")
	flush(t, pool, store)
	var txt string
	if err := admin.QueryRow(ctx, `SELECT query_text FROM query_execution_log LIMIT 1`).Scan(&txt); err != nil || txt != "SELECT 42" {
		t.Fatalf("text=%q err=%v", txt, err)
	}
}

func TestAttachRejectsExistingTracer(t *testing.T) {
	_, cfg, _ := testConfig(t)
	cfg.ConnConfig.Tracer = gost.NewTracer(nil, gost.TracerOptions{})
	if _, _, err := gost.Attach(context.Background(), cfg, gost.AttachOptions{}); err == nil {
		t.Fatal("expected error")
	}
}

func TestReports(t *testing.T) {
	ctx, _, admin := testConfig(t)
	_, err := admin.Exec(ctx, `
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

	top, err := gost.TopQueries(ctx, admin, gost.ReportFilter{}, "")
	if err != nil || len(top) != 4 || top[0].QueryHash != "h2" || top[0].Calls != 1 {
		t.Fatalf("top: %+v err=%v", top, err)
	}
	top, err = gost.TopQueries(ctx, admin, gost.ReportFilter{Limit: 1}, "calls")
	if err != nil || len(top) != 1 || top[0].Calls != 2 {
		t.Fatalf("top by calls: %+v err=%v", top, err)
	}
	if _, err := gost.TopQueries(ctx, admin, gost.ReportFilter{}, "bogus"); err == nil {
		t.Fatal("unknown sort must fail")
	}

	es, err := gost.ErrorStats(ctx, admin, gost.ReportFilter{}, "user")
	if err != nil || len(es) == 0 || es[0].GroupKey != "analyst" || es[0].ErrorPct == nil || *es[0].ErrorPct != 100.0 {
		t.Fatalf("errors: %+v err=%v", es, err)
	}
	es, err = gost.ErrorStats(ctx, admin, gost.ReportFilter{}, "")
	if err != nil || len(es) != 2 || es[0].Total != nil {
		t.Fatalf("errors by sqlstate: %+v err=%v", es, err)
	}

	dv, err := gost.DataVolumes(ctx, admin, gost.ReportFilter{User: "app_user"}, "app")
	if err != nil || len(dv) != 1 || dv[0].RowsTotal == nil || *dv[0].RowsTotal != 52 {
		t.Fatalf("volume: %+v err=%v", dv, err)
	}

	if _, err := gost.Purge(ctx, admin, 0); err == nil {
		t.Fatal("purge with zero duration must fail")
	}
	n, err := gost.Purge(ctx, admin, 24*time.Hour)
	if err != nil || n != 1 {
		t.Fatalf("purge: n=%d err=%v", n, err)
	}
}

// Caller-side overhead of a traced statement vs a plain one.
func BenchmarkTracerOverhead(b *testing.B) {
	dsn := os.Getenv("GOST_TEST_DSN")
	if dsn == "" {
		b.Skip("GOST_TEST_DSN not set")
	}
	ctx := context.Background()
	cfg, _ := pgxpool.ParseConfig(dsn)
	plain, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		b.Fatal(err)
	}
	defer plain.Close()
	b.Run("plain", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			plain.Exec(ctx, "SELECT 1")
		}
	})
	b.Run("traced", func(b *testing.B) {
		pool, store, err := gost.Attach(ctx, cfg, gost.AttachOptions{})
		if err != nil {
			b.Fatal(err)
		}
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			pool.Exec(ctx, "SELECT 1")
		}
		b.StopTimer()
		pool.Close()
		cctx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		store.Close(cctx)
		b.ReportMetric(float64(store.Dropped()), "dropped")
	})
}
