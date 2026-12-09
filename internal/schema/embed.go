package schema

import _ "embed"

// SQL creates the query_execution_log table and its indexes (idempotent).
//
//go:embed schema.sql
var SQL string

// FunctionsSQL creates the gost_* report functions (idempotent, replaces older versions).
//
//go:embed functions.sql
var FunctionsSQL string
