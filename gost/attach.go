package gost

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

// AttachOptions configures Attach.
type AttachOptions struct {
	Tracer TracerOptions
	Store  StoreOptions
	// LogPoolMaxConns caps the connections of the internal pool used only to
	// write the log (default 2).
	LogPoolMaxConns int32
}

// Attach builds the application pool from cfg with the tracer installed and
// starts the background writer on a separate, untraced pool created from the
// same config (otherwise the log inserts would be traced themselves).
//
// The returned Store owns that internal pool: Store.Close flushes the queue and
// then closes it. Shut down in this order: pool.Close(), then store.Close(ctx).
// cfg is not modified. If cfg already has a Tracer, Attach returns an error
// rather than silently replacing it: compose the tracers yourself and use
// NewStore/NewTracer.
func Attach(ctx context.Context, cfg *pgxpool.Config, opts AttachOptions) (*pgxpool.Pool, *Store, error) {
	if cfg.ConnConfig.Tracer != nil {
		return nil, nil, errors.New("gost: pool config already has a Tracer; combine tracers manually with NewTracer")
	}

	logCfg := cfg.Copy()
	logCfg.MaxConns = opts.LogPoolMaxConns
	if logCfg.MaxConns <= 0 {
		logCfg.MaxConns = 2
	}
	if logCfg.MinConns > logCfg.MaxConns {
		logCfg.MinConns = 0
	}
	logPool, err := pgxpool.NewWithConfig(ctx, logCfg)
	if err != nil {
		return nil, nil, err
	}
	store := NewStoreWithOptions(logPool, opts.Store)
	store.ownPool = logPool

	appCfg := cfg.Copy()
	appCfg.ConnConfig.Tracer = NewTracer(store, opts.Tracer)
	pool, err := pgxpool.NewWithConfig(ctx, appCfg)
	if err != nil {
		_ = store.Close(ctx)
		return nil, nil, err
	}
	return pool, store, nil
}
