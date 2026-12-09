package gost

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Store writes records to query_execution_log using a pool WITHOUT a tracer,
// so inserts never re-enter the tracing pipeline.
type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

const insertSQL = `
INSERT INTO query_execution_log
    (query_hash, query_text, user_name, application_name, session_pid,
     started_at, duration_ms, rows_affected, status, sqlstate, error_message)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
`

func (s *Store) Insert(ctx context.Context, r Record) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_, err := s.pool.Exec(ctx, insertSQL,
		r.QueryHash, r.QueryText, r.UserName, r.ApplicationName, r.SessionPID,
		r.StartedAt, r.DurationMs, r.RowsAffected, r.Status, r.SQLState, r.ErrorMessage,
	)
	return err
}
