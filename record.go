package gost

import "time"

// Источники записи (колонка source).
const (
	SourceLib = "lib" // записано встроенным трассером pgx
	SourceLog = "log" // импортировано из JSON-журнала сервера (gst watch)
)

// Статусы выполнения (колонка status).
const (
	StatusSuccess = "success"
	StatusError   = "error"
)

// Record — одна строка таблицы query_execution_log.
// Необязательные поля: nil или пустая строка записываются как NULL.
type Record struct {
	Source string // SourceLib или SourceLog, обязательно

	QueryID         *int64
	QueryText       string // текст с $1, $2: значения аргументов не сохраняются
	DatabaseName    string
	UserName        string
	ApplicationName string
	SessionPID      *int32

	StartedAt  *time.Time
	FinishedAt time.Time // обязательно
	DurationMs *float64

	RowsAffected *int64 // только у source = lib
	ResultSize   *int64 // только у source = lib, пока всегда nil

	Status       string // StatusSuccess или StatusError, обязательно
	SQLState     string
	ErrorMessage string

	// Заполняются только при импорте из журнала сервера (source = log).
	SourceSessionID string
	SourceLineNum   *int64
}
