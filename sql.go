package gost

import _ "embed"

// SchemaSQL — таблица query_execution_log и индексы (sql/schema.sql).
//
//go:embed sql/schema.sql
var SchemaSQL string

// FunctionsSQL — SQL-функции отчётов (sql/functions.sql).
//
//go:embed sql/functions.sql
var FunctionsSQL string
