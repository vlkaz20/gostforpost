package gost

import "time"

const (
	StatusOK    = "ok"
	StatusError = "error"
)

// Record is one executed statement as it is stored in query_execution_log.
type Record struct {
	QueryHash       string
	QueryText       *string // nil unless text logging is enabled
	UserName        string
	ApplicationName string
	SessionPID      int32
	StartedAt       time.Time
	DurationMs      float64
	RowsAffected    *int64 // nil for errors and for statements without a row count
	Status          string
	SQLState        string
	ErrorMessage    string
}
