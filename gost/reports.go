package gost

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Querier is satisfied by *pgxpool.Pool, *pgx.Conn and pgx.Tx. Pass an
// untraced handle, otherwise the report queries end up in the log as well.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// ReportFilter is the window and filters shared by all report functions.
// Zero values mean the SQL defaults: Since = now()-1 day, Until = now(),
// no user/application filter, Limit = 20.
type ReportFilter struct {
	Since, Until time.Time
	User, App    string
	Limit        int
}

func (f ReportFilter) args() (since, until *time.Time, user, app *string, limit *int) {
	if !f.Since.IsZero() {
		since = &f.Since
	}
	if !f.Until.IsZero() {
		until = &f.Until
	}
	if f.User != "" {
		user = &f.User
	}
	if f.App != "" {
		app = &f.App
	}
	if f.Limit > 0 {
		limit = &f.Limit
	}
	return
}

// TopQuery is one row of gost_top_queries.
type TopQuery struct {
	QueryHash string
	Calls     int64
	Errors    int64
	TotalMs   float64
	MeanMs    float64
	MaxMs     float64
	RowsTotal *int64
	QueryText *string // nil unless text logging was enabled
}

// TopQueries calls gost_top_queries. sort is total | mean | max | calls
// (empty = total).
func TopQueries(ctx context.Context, db Querier, f ReportFilter, sort string) ([]TopQuery, error) {
	since, until, user, app, limit := f.args()
	var srt *string
	if sort != "" {
		srt = &sort
	}
	rows, err := db.Query(ctx, `SELECT query_hash, calls, errors, total_ms, mean_ms, max_ms, rows_total, query_text
		FROM gost_top_queries(coalesce($1, now() - interval '1 day'), coalesce($2, now()), $3, $4, coalesce($5, 20), coalesce($6, 'total'))`,
		since, until, user, app, limit, srt)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (TopQuery, error) {
		var t TopQuery
		err := r.Scan(&t.QueryHash, &t.Calls, &t.Errors, &t.TotalMs, &t.MeanMs, &t.MaxMs, &t.RowsTotal, &t.QueryText)
		return t, err
	})
}

// ErrorStat is one row of gost_error_stats. Total and ErrorPct are nil when
// grouping by sqlstate.
type ErrorStat struct {
	GroupKey      string
	Errors        int64
	Total         *int64
	ErrorPct      *float64
	LastErrorAt   *time.Time
	SampleMessage *string
	SampleQuery   *string
}

// ErrorStats calls gost_error_stats. groupBy is sqlstate | user | app | query
// (empty = sqlstate).
func ErrorStats(ctx context.Context, db Querier, f ReportFilter, groupBy string) ([]ErrorStat, error) {
	since, until, user, app, limit := f.args()
	var g *string
	if groupBy != "" {
		g = &groupBy
	}
	rows, err := db.Query(ctx, `SELECT group_key, errors, total, error_pct::float8, last_error_at, sample_message, sample_query
		FROM gost_error_stats(coalesce($1, now() - interval '1 day'), coalesce($2, now()), $3, $4, coalesce($5, 'sqlstate'), coalesce($6, 20))`,
		since, until, user, app, g, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ErrorStat, error) {
		var e ErrorStat
		err := r.Scan(&e.GroupKey, &e.Errors, &e.Total, &e.ErrorPct, &e.LastErrorAt, &e.SampleMessage, &e.SampleQuery)
		return e, err
	})
}

// DataVolume is one row of gost_data_volume.
type DataVolume struct {
	GroupKey  string
	Queries   int64
	Errors    int64
	RowsTotal *int64
	TotalMs   float64
}

// DataVolumes calls gost_data_volume. groupBy is user | app | user_app
// (empty = user_app).
func DataVolumes(ctx context.Context, db Querier, f ReportFilter, groupBy string) ([]DataVolume, error) {
	since, until, user, app, limit := f.args()
	var g *string
	if groupBy != "" {
		g = &groupBy
	}
	rows, err := db.Query(ctx, `SELECT group_key, queries, errors, rows_total, total_ms
		FROM gost_data_volume(coalesce($1, now() - interval '1 day'), coalesce($2, now()), $3, $4, coalesce($5, 'user_app'), coalesce($6, 20))`,
		since, until, user, app, g, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (DataVolume, error) {
		var v DataVolume
		err := r.Scan(&v.GroupKey, &v.Queries, &v.Errors, &v.RowsTotal, &v.TotalMs)
		return v, err
	})
}

// Purge calls gost_purge and returns how many log rows older than olderThan
// were deleted. olderThan must be positive.
func Purge(ctx context.Context, db Querier, olderThan time.Duration) (int64, error) {
	rows, err := db.Query(ctx, `SELECT gost_purge(make_interval(secs => $1::double precision))`, olderThan.Seconds())
	if err != nil {
		return 0, err
	}
	return pgx.CollectOneRow(rows, pgx.RowTo[int64])
}
