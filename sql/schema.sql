-- Таблица детальных записей о выполнении запросов.
CREATE TABLE IF NOT EXISTS query_execution_log (
    id                BIGSERIAL PRIMARY KEY,

    source            TEXT NOT NULL CHECK (source IN ('lib', 'log')),

    query_id          BIGINT,
    query_text        TEXT,

    database_name     TEXT,
    user_name         TEXT,
    application_name  TEXT,
    session_pid       INTEGER,

    started_at        TIMESTAMPTZ,
    finished_at       TIMESTAMPTZ NOT NULL,
    duration_ms       DOUBLE PRECISION,

    rows_affected     BIGINT,
    result_size       BIGINT,

    status            TEXT NOT NULL CHECK (status IN ('success', 'error')),
    sqlstate          TEXT,
    error_message     TEXT,

    -- только для source = 'log': защита от повторного импорта одной и той же строки журнала
    source_session_id TEXT,
    source_line_num   BIGINT,

    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (source_session_id, source_line_num)
);

-- Все отчёты строятся по окну времени.
CREATE INDEX IF NOT EXISTS query_execution_log_finished_at_idx
    ON query_execution_log (finished_at);
