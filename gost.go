// Package gost — библиотека расширенной статистики SQL-запросов
// для приложений на Go (pgx v5) поверх pg_stat_statements.
//
// Состав:
//
//	Writer — единая точка записи в query_execution_log (writer.go)
//	Tracer — pgx.QueryTracer, поставляет записи с source = "lib" (tracer.go, в разработке)
package gost
