// Package gost logs every statement executed through a pgx v5 pool into the
// query_execution_log table and reads that log back through SQL report
// functions (gost_top_queries, gost_error_stats, gost_data_volume, gost_purge).
//
// Minimal setup:
//
//	cfg, _ := pgxpool.ParseConfig(dsn)
//	pool, store, err := gost.Attach(ctx, cfg, gost.AttachOptions{})
//	if err != nil { ... }
//	defer store.Close(ctx) // after pool.Close(); flushes the queue
//	defer pool.Close()
//
// The table and functions are created once with Install (or applied from your
// own migrations using SchemaSQL and FunctionsSQL).
package gost
