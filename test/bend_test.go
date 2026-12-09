//go:build integration

package test

import (
	"context"
	"os"
	"testing"

	"github.com/vlkaz20/gostforpost/internal/config"
	"github.com/vlkaz20/gostforpost/internal/gost"
)

// Measures the tracer's overhead on a fast query that is below the
// slow threshold, i.e. the tracer's shouldLog early-exit path.
func BenchmarkTracerOverhead(b *testing.B) {
	dsn := os.Getenv("GOST_TEST_DSN")
	if dsn == "" {
		b.Skip("GOST_TEST_DSN not set")
	}
	ctx := context.Background()

	poolB, err := config.Open(ctx, dsn, nil)
	if err != nil {
		b.Fatal(err)
	}
	defer poolB.Close()

	store := gost.NewStore(poolB)
	tracer := gost.NewTracer(store, gost.TracerOptions{SlowMs: 10_000, LogErrors: true})

	plain, err := config.Open(ctx, dsn, nil)
	if err != nil {
		b.Fatal(err)
	}
	defer plain.Close()

	traced, err := config.Open(ctx, dsn, tracer)
	if err != nil {
		b.Fatal(err)
	}
	defer traced.Close()

	b.Run("plain", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := plain.Exec(ctx, "SELECT 1"); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("traced", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := traced.Exec(ctx, "SELECT 1"); err != nil {
				b.Fatal(err)
			}
		}
	})
}
