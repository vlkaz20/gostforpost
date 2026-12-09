//go:build integration

package test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/vlkaz20/gostforpost/gost"
	"github.com/vlkaz20/gostforpost/internal/config"
)

// Measures the overhead the tracer adds to the caller of a fast query:
// building the record and enqueueing it. The insert itself happens in the
// background. Reported metrics:
//
//	dropped  records discarded because the queue filled up during the run
//	written  rows that actually reached query_execution_log
//
// The Go testing package calls the benchmark function several times (first
// with b.N=1), so every call builds and closes its own store.
func BenchmarkTracerOverhead(b *testing.B) {
	dsn := os.Getenv("GOST_TEST_DSN")
	if dsn == "" {
		b.Skip("GOST_TEST_DSN not set")
	}
	ctx := context.Background()

	plain, err := config.Open(ctx, dsn, nil)
	if err != nil {
		b.Fatal(err)
	}
	defer plain.Close()

	b.Run("plain", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := plain.Exec(ctx, "SELECT 1"); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("traced", func(b *testing.B) {
		poolB, err := config.Open(ctx, dsn, nil)
		if err != nil {
			b.Fatal(err)
		}
		defer poolB.Close()
		if _, err := poolB.Exec(ctx, "TRUNCATE query_execution_log"); err != nil {
			b.Fatal(err)
		}

		store := gost.NewStore(poolB)
		traced, err := config.Open(ctx, dsn, gost.NewTracer(store, gost.TracerOptions{}))
		if err != nil {
			b.Fatal(err)
		}
		defer traced.Close()

		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			if _, err := traced.Exec(ctx, "SELECT 1"); err != nil {
				b.Fatal(err)
			}
		}
		b.StopTimer()

		cctx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		if err := store.Close(cctx); err != nil {
			b.Fatal(err)
		}
		var written int64
		if err := poolB.QueryRow(ctx, "SELECT count(*) FROM query_execution_log").Scan(&written); err != nil {
			b.Fatal(err)
		}
		b.ReportMetric(float64(store.Dropped()), "dropped")
		b.ReportMetric(float64(written), "written")
	})
}
