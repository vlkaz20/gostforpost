package gost

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type fakeSender struct {
	mu      sync.Mutex
	sizes   []int
	entered chan struct{} // closed on first SendBatch, if non-nil
	block   chan struct{} // SendBatch waits for it to be closed, if non-nil
	once    sync.Once
}

func (f *fakeSender) SendBatch(_ context.Context, b *pgx.Batch) pgx.BatchResults {
	f.mu.Lock()
	f.sizes = append(f.sizes, b.Len())
	f.mu.Unlock()
	if f.entered != nil {
		f.once.Do(func() { close(f.entered) })
	}
	if f.block != nil {
		<-f.block
	}
	return fakeResults{}
}

func (f *fakeSender) total() (n int, batches int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range f.sizes {
		n += s
	}
	return n, len(f.sizes)
}

type fakeResults struct{}

func (fakeResults) Exec() (pgconn.CommandTag, error) { return pgconn.CommandTag{}, nil }
func (fakeResults) Query() (pgx.Rows, error)         { return nil, nil }
func (fakeResults) QueryRow() pgx.Row                { return nil }
func (fakeResults) Close() error                     { return nil }

func rec() Record {
	return Record{QueryHash: "h", StartedAt: time.Now(), Status: StatusOK}
}

func closeCtx(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestStoreFlushesEverythingOnClose(t *testing.T) {
	f := &fakeSender{}
	s := newStore(f, StoreOptions{QueueSize: 1000})
	for i := 0; i < 250; i++ {
		if !s.Write(rec()) {
			t.Fatal("write must not be dropped with free queue space")
		}
	}
	if err := s.Close(closeCtx(t)); err != nil {
		t.Fatal(err)
	}
	n, _ := f.total()
	if n != 250 {
		t.Fatalf("expected 250 records written, got %d", n)
	}
	for _, size := range f.sizes {
		if size > maxBatch {
			t.Fatalf("batch of %d exceeds limit %d", size, maxBatch)
		}
	}
}

func TestStoreDropsWhenQueueIsFull(t *testing.T) {
	f := &fakeSender{entered: make(chan struct{}), block: make(chan struct{})}
	s := newStore(f, StoreOptions{QueueSize: 2})

	s.Write(rec())
	<-f.entered // worker is now stuck inside SendBatch with the first record

	accepted := 0
	for i := 0; i < 10; i++ {
		if s.Write(rec()) {
			accepted++
		}
	}
	if accepted != 2 {
		t.Fatalf("queue of 2 must accept exactly 2, accepted %d", accepted)
	}
	if s.Dropped() != 8 {
		t.Fatalf("expected 8 dropped, got %d", s.Dropped())
	}

	close(f.block)
	if err := s.Close(closeCtx(t)); err != nil {
		t.Fatal(err)
	}
	if n, _ := f.total(); n != 3 {
		t.Fatalf("expected 3 records written (1 in flight + 2 queued), got %d", n)
	}
}

func TestStoreWriteDoesNotBlockOnSlowDatabase(t *testing.T) {
	f := &fakeSender{entered: make(chan struct{}), block: make(chan struct{})}
	s := newStore(f, StoreOptions{QueueSize: 1})
	defer func() { close(f.block); s.Close(closeCtx(t)) }()

	s.Write(rec())
	<-f.entered

	done := make(chan struct{})
	go func() {
		for i := 0; i < 1000; i++ {
			s.Write(rec())
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Write blocked while the database was stalled")
	}
}

func TestStoreWriteAfterClose(t *testing.T) {
	s := newStore(&fakeSender{}, StoreOptions{})
	if err := s.Close(closeCtx(t)); err != nil {
		t.Fatal(err)
	}
	if s.Write(rec()) {
		t.Fatal("write after Close must be rejected")
	}
	if err := s.Close(closeCtx(t)); err != nil {
		t.Fatalf("second Close must be a no-op, got %v", err)
	}
}

// Caller-side cost of one traced statement: record construction (including the
// SHA-256 of the SQL) plus the non-blocking enqueue. No database involved.
func BenchmarkRecordAndWrite(b *testing.B) {
	s := newStore(&fakeSender{}, StoreOptions{QueueSize: 1 << 16})
	st := &traceState{start: time.Now(), sql: "SELECT id, name FROM users WHERE email = $1 AND active"}
	tag := pgconn.NewCommandTag("SELECT 1")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.Write(buildRecord(st, time.Now(), tag, nil, "app_user", "shop-api", 42, false))
	}
	b.StopTimer()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = s.Close(ctx)
}
