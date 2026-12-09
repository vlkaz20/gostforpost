package gost

import (
	"context"
	"errors"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type ctxKey int

const (
	startKey ctxKey = iota
	sqlKey
)

type TracerOptions struct {
	SlowMs    float64
	LogText   bool
	LogErrors bool
}

func TracerOptionsFromEnv() TracerOptions {
	opts := TracerOptions{SlowMs: 100, LogErrors: true}
	if v := os.Getenv("GOST_SLOW_MS"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f >= 0 {
			opts.SlowMs = f
		}
	}
	if os.Getenv("GOST_LOG_TEXT") == "1" {
		opts.LogText = true
	}
	if os.Getenv("GOST_LOG_ERRORS") == "0" {
		opts.LogErrors = false
	}
	return opts
}

type Tracer struct {
	store     *Store
	slowMs    float64
	logText   bool
	logErrors bool
}

func NewTracer(store *Store, opts TracerOptions) *Tracer {
	return &Tracer{
		store:     store,
		slowMs:    opts.SlowMs,
		logText:   opts.LogText,
		logErrors: opts.LogErrors,
	}
}

func (t *Tracer) shouldLog(status string, durationMs float64) bool {
	// GoST records every completed query. SlowMs and LogErrors are kept in
	// TracerOptions for source compatibility with earlier releases.
	return true
}

func (t *Tracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	ctx = context.WithValue(ctx, startKey, time.Now())
	ctx = context.WithValue(ctx, sqlKey, d.SQL)
	return ctx
}

func (t *Tracer) TraceQueryEnd(ctx context.Context, conn *pgx.Conn, d pgx.TraceQueryEndData) {
	start, _ := ctx.Value(startKey).(time.Time)
	sql, _ := ctx.Value(sqlKey).(string)
	if start.IsZero() {
		return
	}
	durationMs := float64(time.Since(start).Microseconds()) / 1000.0

	status := StatusOK
	var sqlstate, errMsg string
	if d.Err != nil {
		status = StatusError
		var pgErr *pgconn.PgError
		if errors.As(d.Err, &pgErr) {
			sqlstate = pgErr.Code
			errMsg = truncate(pgErr.Message, 500)
		} else {
			errMsg = truncate(d.Err.Error(), 500)
		}
	}

	if !t.shouldLog(status, durationMs) {
		return
	}

	var queryText *string
	if t.logText {
		s := truncate(sql, 2000)
		queryText = &s
	}

	rec := Record{
		QueryHash:       MaskHash(sql),
		QueryText:       queryText,
		UserName:        conn.Config().User,
		ApplicationName: conn.PgConn().ParameterStatus("application_name"),
		SessionPID:      int32(conn.PgConn().PID()),
		StartedAt:       start,
		DurationMs:      durationMs,
		RowsAffected:    d.CommandTag.RowsAffected(),
		Status:          status,
		SQLState:        sqlstate,
		ErrorMessage:    errMsg,
	}

	// The caller's ctx may be cancelled (statement_timeout, shutdown);
	// log on a fresh context so the record survives.
	bg, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := t.store.Insert(bg, rec); err != nil {
		// Never hide a failed log write: the application query has already
		// completed, so report the logging failure without changing its result.
		log.Printf("gost: failed to write query log: %v", err)
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
