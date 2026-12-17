CREATE TABLE IF NOT EXISTS query_execution_log (
    id               BIGSERIAL PRIMARY KEY,
    query_hash       TEXT NOT NULL,
    query_text       TEXT,
    user_name        TEXT,
    application_name TEXT,
    session_pid      INTEGER,
    started_at       TIMESTAMPTZ NOT NULL,
    duration_ms      DOUBLE PRECISION NOT NULL,
    rows_affected    BIGINT,
    status           TEXT NOT NULL,
    sqlstate         TEXT,
    error_message    TEXT
);

CREATE INDEX IF NOT EXISTS query_execution_log_started_at_idx
    ON query_execution_log (started_at);

CREATE INDEX IF NOT EXISTS query_execution_log_hash_idx
    ON query_execution_log (query_hash);

CREATE INDEX IF NOT EXISTS query_execution_log_errors_idx
    ON query_execution_log (started_at) WHERE status = 'error';