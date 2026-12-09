package gost

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Ошибки, которые возвращает Submit.
var (
	ErrInvalidSource = errors.New("gost: не задан source (lib или log)")
	ErrInvalidStatus = errors.New("gost: не задан status (success или error)")
	ErrNoFinishedAt  = errors.New("gost: не задан finished_at")
	ErrClosed        = errors.New("gost: writer закрыт")
	ErrBufferFull    = errors.New("gost: буфер заполнен, запись отброшена")
)

// OverflowMode — что делать с записью, если буфер заполнен.
type OverflowMode int

const (
	// Drop — отбросить запись и увеличить счётчик Dropped.
	// Для приложений: они никогда не ждут журнал.
	Drop OverflowMode = iota
	// Block — ждать место в буфере. Для gst watch: строки журнала терять нельзя.
	Block
)

// WriterOptions — настройки Writer.
type WriterOptions struct {
	BufferSize int          // размер буфера, по умолчанию 1024
	Overflow   OverflowMode // Drop (по умолчанию) или Block
	Mask       MaskMode     // обработка текста SQL, по умолчанию MaskOff
	OnError    func(error)  // вызывается при ошибке INSERT; может быть nil
}

const insertTimeout = 5 * time.Second

const insertSQL = `
INSERT INTO query_execution_log (
	source, query_id, query_text, database_name, user_name, application_name,
	session_pid, started_at, finished_at, duration_ms, rows_affected, result_size,
	status, sqlstate, error_message, source_session_id, source_line_num
) VALUES (
	$1, $2, NULLIF($3::text, ''), NULLIF($4::text, ''), NULLIF($5::text, ''), NULLIF($6::text, ''),
	$7, $8, $9, $10, $11, $12,
	$13, NULLIF($14::text, ''), NULLIF($15::text, ''), NULLIF($16::text, ''), $17
)
ON CONFLICT DO NOTHING`

// Writer — единственная точка записи в query_execution_log.
// И трассер pgx (source = lib), и gst watch (source = log) добавляют записи
// только через Submit.
type Writer struct {
	pool    *pgxpool.Pool
	opts    WriterOptions
	ch      chan Record
	done    chan struct{}
	mu      sync.RWMutex // защищает от Submit после Close
	closed  bool
	dropped atomic.Uint64
}

// NewWriter создаёт Writer и запускает горутину, которая вставляет записи.
//
// pool должен быть ОТДЕЛЬНЫМ пулом без трассера gost, иначе библиотека
// начнёт логировать собственные INSERT.
func NewWriter(pool *pgxpool.Pool, opts WriterOptions) (*Writer, error) {
	if opts.Mask == MaskLiterals {
		return nil, ErrMaskNotImplemented
	}
	if opts.BufferSize <= 0 {
		opts.BufferSize = 1024
	}
	w := &Writer{
		pool: pool,
		opts: opts,
		ch:   make(chan Record, opts.BufferSize),
		done: make(chan struct{}),
	}
	go w.run()
	return w, nil
}

// Submit проверяет запись, применяет маскирование и ставит её в очередь на вставку.
// Это единственный способ добавить запись.
func (w *Writer) Submit(r Record) error {
	if r.Source != SourceLib && r.Source != SourceLog {
		return ErrInvalidSource
	}
	if r.Status != StatusSuccess && r.Status != StatusError {
		return ErrInvalidStatus
	}
	if r.FinishedAt.IsZero() {
		return ErrNoFinishedAt
	}
	applyMask(w.opts.Mask, &r)

	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.closed {
		return ErrClosed
	}
	if w.opts.Overflow == Block {
		w.ch <- r
		return nil
	}
	select {
	case w.ch <- r:
		return nil
	default:
		w.dropped.Add(1)
		return ErrBufferFull
	}
}

// Dropped возвращает число записей, отброшенных из-за переполнения буфера.
func (w *Writer) Dropped() uint64 {
	return w.dropped.Load()
}

// Close перестаёт принимать записи, дописывает очередь и ждёт завершения
// (или отмены ctx). Повторный вызов безопасен.
func (w *Writer) Close(ctx context.Context) error {
	w.mu.Lock()
	if !w.closed {
		w.closed = true
		close(w.ch)
	}
	w.mu.Unlock()

	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *Writer) run() {
	defer close(w.done)
	for r := range w.ch {
		w.insert(r)
	}
}

func (w *Writer) insert(r Record) {
	ctx, cancel := context.WithTimeout(context.Background(), insertTimeout)
	defer cancel()
	_, err := w.pool.Exec(ctx, insertSQL,
		r.Source, r.QueryID, r.QueryText, r.DatabaseName, r.UserName, r.ApplicationName,
		r.SessionPID, r.StartedAt, r.FinishedAt, r.DurationMs, r.RowsAffected, r.ResultSize,
		r.Status, r.SQLState, r.ErrorMessage, r.SourceSessionID, r.SourceLineNum)
	if err != nil && w.opts.OnError != nil {
		w.opts.OnError(err)
	}
}
