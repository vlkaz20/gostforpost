package gost

import (
	"context"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultQueueSize = 4096
	maxBatch         = 100
	flushTimeout     = 5 * time.Second
)

const insertSQL = `
INSERT INTO query_execution_log
    (query_hash, query_text, user_name, application_name, session_pid,
     started_at, duration_ms, rows_affected, status, sqlstate, error_message)
VALUES ($1, $2, NULLIF($3::text, ''), NULLIF($4::text, ''), NULLIF($5::integer, 0),
        $6, $7, $8, $9, NULLIF($10::text, ''), NULLIF($11::text, ''))
`

// BatchSender is what Store needs from a database handle. *pgxpool.Pool,
// *pgx.Conn and pgx.Tx all satisfy it.
type BatchSender interface {
	SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults
}

// StoreOptions tunes the background writer.
type StoreOptions struct {
	// QueueSize is the number of records buffered in memory (default 4096).
	QueueSize int
	// OnError receives write failures. Default: log.Printf.
	OnError func(error)
}

// Store writes records to query_execution_log in the background.
//
// Write never blocks the application: records go into a bounded in-memory
// queue, a single goroutine drains it and sends up to 100 records per round
// trip. When the queue is full new records are dropped and counted (Dropped),
// so a slow or unavailable log database cannot slow the application down.
//
// The pool passed to NewStore must NOT have the tracer attached, otherwise
// inserts would be traced and logged themselves.
type Store struct {
	db      BatchSender
	ownPool *pgxpool.Pool // closed by Close; set only by Attach
	ch      chan Record
	done    chan struct{}
	onError func(error)
	dropped atomic.Uint64

	mu     sync.RWMutex // guards closed against concurrent Write/Close
	closed bool
}

// NewStore starts a background writer on db (normally a *pgxpool.Pool without
// the tracer attached).
func NewStore(db BatchSender) *Store {
	return NewStoreWithOptions(db, StoreOptions{})
}

func NewStoreWithOptions(db BatchSender, opts StoreOptions) *Store {
	return newStore(db, opts)
}

func newStore(db BatchSender, opts StoreOptions) *Store {
	if opts.QueueSize <= 0 {
		opts.QueueSize = defaultQueueSize
	}
	if opts.OnError == nil {
		opts.OnError = func(err error) { log.Printf("gost: %v", err) }
	}
	s := &Store{
		db:      db,
		ch:      make(chan Record, opts.QueueSize),
		done:    make(chan struct{}),
		onError: opts.OnError,
	}
	go s.run()
	return s
}

// Write enqueues a record without blocking. It reports false if the record was
// dropped because the queue is full or the store is closed.
func (s *Store) Write(r Record) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return false
	}
	select {
	case s.ch <- r:
		return true
	default:
		s.dropped.Add(1)
		return false
	}
}

// Dropped returns how many records were discarded because the queue was full.
func (s *Store) Dropped() uint64 { return s.dropped.Load() }

// Close stops accepting records and waits until everything queued has been
// written or ctx expires. It is safe to call more than once.
func (s *Store) Close(ctx context.Context) error {
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		close(s.ch)
	}
	s.mu.Unlock()

	select {
	case <-s.done:
		if s.ownPool != nil {
			s.ownPool.Close()
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Store) run() {
	defer close(s.done)
	batch := make([]Record, 0, maxBatch)
	for r := range s.ch {
		batch = append(batch[:0], r)
	fill:
		for len(batch) < maxBatch {
			select {
			case next, ok := <-s.ch:
				if !ok {
					break fill
				}
				batch = append(batch, next)
			default:
				break fill
			}
		}
		s.flush(batch)
	}
}

func (s *Store) flush(recs []Record) {
	ctx, cancel := context.WithTimeout(context.Background(), flushTimeout)
	defer cancel()

	b := &pgx.Batch{}
	for i := range recs {
		r := &recs[i]
		b.Queue(insertSQL,
			r.QueryHash, r.QueryText, r.UserName, r.ApplicationName, r.SessionPID,
			r.StartedAt, r.DurationMs, r.RowsAffected, r.Status, r.SQLState, r.ErrorMessage)
	}

	br := s.db.SendBatch(ctx, b)
	var first error
	for range recs {
		if _, err := br.Exec(); err != nil && first == nil {
			first = err
		}
	}
	if err := br.Close(); err != nil && first == nil {
		first = err
	}
	if first != nil {
		s.onError(&WriteError{Lost: len(recs), Err: first})
	}
}

// WriteError reports a failed batch insert.
type WriteError struct {
	Lost int
	Err  error
}

func (e *WriteError) Error() string {
	return fmt.Sprintf("failed to write query log (%d records lost): %v", e.Lost, e.Err)
}

func (e *WriteError) Unwrap() error { return e.Err }
