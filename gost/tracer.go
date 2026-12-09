package gost

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// TracerOptions controls what the tracer records.
type TracerOptions struct {
	// LogText stores the SQL text (truncated to 2000 bytes) and the full
	// server error message. When false (default) only the SQL hash is stored
	// and error messages are stripped of data values.
	LogText bool
}

// TracerOptionsFromEnv reads GOST_LOG_TEXT=1.
func TracerOptionsFromEnv() TracerOptions {
	return TracerOptions{LogText: os.Getenv("GOST_LOG_TEXT") == "1"}
}

// Tracer is a pgx.QueryTracer that records every completed statement.
// Attach it to ConnConfig.Tracer of the application pool.
type Tracer struct {
	store   *Store
	logText bool
}

var _ pgx.QueryTracer = (*Tracer)(nil)

func NewTracer(store *Store, opts TracerOptions) *Tracer {
	return &Tracer{store: store, logText: opts.LogText}
}

type ctxKey struct{}

type traceState struct {
	start time.Time
	sql   string
}

func (t *Tracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	return context.WithValue(ctx, ctxKey{}, &traceState{start: time.Now(), sql: d.SQL})
}

func (t *Tracer) TraceQueryEnd(ctx context.Context, conn *pgx.Conn, d pgx.TraceQueryEndData) {
	st, _ := ctx.Value(ctxKey{}).(*traceState)
	if st == nil {
		return
	}
	pgc := conn.PgConn()
	// session_authorization is reported by the server on connect, so it is
	// available without conn.Config(), which deep-copies the config on every call.
	user := pgc.ParameterStatus("session_authorization")
	if user == "" {
		user = conn.Config().User
	}
	rec := buildRecord(st, time.Now(), d.CommandTag, d.Err,
		user, pgc.ParameterStatus("application_name"), int32(pgc.PID()), t.logText)
	t.store.Write(rec) // never blocks; drops (and counts) when the queue is full
}

func buildRecord(st *traceState, end time.Time, tag pgconn.CommandTag, qerr error,
	user, app string, pid int32, logText bool) Record {

	rec := Record{
		QueryHash:       MaskHash(st.sql),
		UserName:        user,
		ApplicationName: app,
		SessionPID:      pid,
		StartedAt:       st.start,
		DurationMs:      float64(end.Sub(st.start).Microseconds()) / 1000.0,
		Status:          StatusOK,
	}
	if logText {
		s := truncate(st.sql, 2000)
		rec.QueryText = &s
	}

	if qerr != nil {
		rec.Status = StatusError
		msg, state := qerr.Error(), ""
		var pgErr *pgconn.PgError
		if errors.As(qerr, &pgErr) {
			msg, state = pgErr.Message, pgErr.Code
		}
		rec.SQLState = state
		if !logText {
			msg = sanitizeErrorMessage(msg, state)
		}
		rec.ErrorMessage = truncate(msg, 500)
		return rec
	}

	if hasRowCount(tag) {
		n := tag.RowsAffected()
		rec.RowsAffected = &n
	}
	return rec
}

// hasRowCount reports whether the command tag carries a meaningful row count
// (DDL and utility commands report 0, which would pollute volume reports).
func hasRowCount(tag pgconn.CommandTag) bool {
	s := tag.String()
	for _, verb := range [...]string{"SELECT", "INSERT", "UPDATE", "DELETE", "MERGE", "COPY", "FETCH", "MOVE"} {
		if strings.HasPrefix(s, verb) {
			return true
		}
	}
	return false
}
