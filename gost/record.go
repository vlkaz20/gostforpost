package gost

import "time"

const (
	StatusOK    = "ok"
	StatusError = "error"
)

type Record struct {
	QueryHash       string
	QueryText       *string
	UserName        string
	ApplicationName string
	SessionPID      int32
	StartedAt       time.Time
	DurationMs      float64
	RowsAffected    int64
	Status          string
	SQLState        string
	ErrorMessage    string
}
