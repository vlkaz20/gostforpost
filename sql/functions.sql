-- Функции отчётов GoST.
-- Все принимают окно времени и необязательные фильтры. По умолчанию: последние сутки, без фильтров.
-- Права на чтение определяются правами на таблицу query_execution_log (SECURITY INVOKER).
-- Часть полей заполняет только библиотека (source = 'lib'): rows_affected, result_size.
-- Успешные запросы из журнала сервера (source = 'log') попадают в таблицу лишь выше порога
-- log_min_duration_statement, поэтому доли ошибок считаются среди записей таблицы.

-- Топ запросов по времени выполнения.
-- p_sort: total | mean | max | calls.
-- Учитываются записи с известной длительностью (у ошибок из журнала сервера её нет).
CREATE OR REPLACE FUNCTION gost_top_queries(
    p_since timestamptz DEFAULT now() - interval '1 day',
    p_until timestamptz DEFAULT now(),
    p_user  text        DEFAULT NULL,
    p_app   text        DEFAULT NULL,
    p_limit integer     DEFAULT 20,
    p_sort  text        DEFAULT 'total'
)
RETURNS TABLE (
    query_text text,
    calls      bigint,
    total_ms   double precision,
    mean_ms    double precision,
    max_ms     double precision,
    rows_total bigint
)
LANGUAGE plpgsql STABLE
AS $$
#variable_conflict use_column
BEGIN
    IF p_sort NOT IN ('total', 'mean', 'max', 'calls') THEN
        RAISE EXCEPTION 'gost_top_queries: неизвестная сортировка "%" (допустимо: total, mean, max, calls)', p_sort;
    END IF;

    RETURN QUERY
    SELECT s.query_text, s.calls, s.total_ms, s.mean_ms, s.max_ms, s.rows_total
    FROM (
        SELECT l.query_text                    AS query_text,
               count(*)::bigint                AS calls,
               sum(l.duration_ms)              AS total_ms,
               avg(l.duration_ms)              AS mean_ms,
               max(l.duration_ms)              AS max_ms,
               sum(l.rows_affected)::bigint    AS rows_total
        FROM query_execution_log l
        WHERE l.finished_at >= p_since
          AND l.finished_at <  p_until
          AND l.duration_ms IS NOT NULL
          AND (p_user IS NULL OR l.user_name = p_user)
          AND (p_app  IS NULL OR l.application_name = p_app)
        GROUP BY l.query_text
    ) s
    ORDER BY CASE p_sort
                 WHEN 'total' THEN s.total_ms
                 WHEN 'mean'  THEN s.mean_ms
                 WHEN 'max'   THEN s.max_ms
                 WHEN 'calls' THEN s.calls::double precision
             END DESC NULLS LAST,
             s.query_text
    LIMIT p_limit;
END
$$;

-- Частота ошибок.
-- p_group_by: sqlstate | user | app | query.
-- Показываются только группы, где есть ошибки.
-- total и error_pct (доля ошибок среди записей группы) не считаются для группировки по sqlstate.
CREATE OR REPLACE FUNCTION gost_error_stats(
    p_since    timestamptz DEFAULT now() - interval '1 day',
    p_until    timestamptz DEFAULT now(),
    p_user     text        DEFAULT NULL,
    p_app      text        DEFAULT NULL,
    p_group_by text        DEFAULT 'sqlstate',
    p_limit    integer     DEFAULT 20
)
RETURNS TABLE (
    group_key      text,
    errors         bigint,
    total          bigint,
    error_pct      numeric,
    last_error_at  timestamptz,
    sample_message text
)
LANGUAGE plpgsql STABLE
AS $$
#variable_conflict use_column
BEGIN
    IF p_group_by NOT IN ('sqlstate', 'user', 'app', 'query') THEN
        RAISE EXCEPTION 'gost_error_stats: неизвестная группировка "%" (допустимо: sqlstate, user, app, query)', p_group_by;
    END IF;

    RETURN QUERY
    SELECT g.k,
           g.errors,
           CASE WHEN p_group_by = 'sqlstate' THEN NULL::bigint ELSE g.total END,
           CASE WHEN p_group_by = 'sqlstate' THEN NULL::numeric
                ELSE round(100.0 * g.errors / NULLIF(g.total, 0), 1) END,
           g.last_at,
           g.sample
    FROM (
        SELECT CASE p_group_by
                   WHEN 'sqlstate' THEN coalesce(l.sqlstate, '-')
                   WHEN 'user'     THEN coalesce(l.user_name, '-')
                   WHEN 'app'      THEN coalesce(l.application_name, '-')
                   WHEN 'query'    THEN coalesce(l.query_text, '-')
               END                                                         AS k,
               count(*) FILTER (WHERE l.status = 'error')::bigint          AS errors,
               count(*)::bigint                                            AS total,
               max(l.finished_at) FILTER (WHERE l.status = 'error')        AS last_at,
               max(l.error_message) FILTER (WHERE l.status = 'error')      AS sample
        FROM query_execution_log l
        WHERE l.finished_at >= p_since
          AND l.finished_at <  p_until
          AND (p_user IS NULL OR l.user_name = p_user)
          AND (p_app  IS NULL OR l.application_name = p_app)
        GROUP BY 1
    ) g
    WHERE g.errors > 0
    ORDER BY g.errors DESC, g.k
    LIMIT p_limit;
END
$$;

-- Объём обработанных данных.
-- p_group_by: user | app | user_app.
-- rows_total и bytes_total заполняет только библиотека; для записей из журнала сервера они пусты,
-- тогда о нагрузке говорят queries и total_ms.
CREATE OR REPLACE FUNCTION gost_data_volume(
    p_since    timestamptz DEFAULT now() - interval '1 day',
    p_until    timestamptz DEFAULT now(),
    p_user     text        DEFAULT NULL,
    p_app      text        DEFAULT NULL,
    p_group_by text        DEFAULT 'user',
    p_limit    integer     DEFAULT 20
)
RETURNS TABLE (
    group_key   text,
    queries     bigint,
    rows_total  bigint,
    bytes_total bigint,
    total_ms    double precision
)
LANGUAGE plpgsql STABLE
AS $$
#variable_conflict use_column
BEGIN
    IF p_group_by NOT IN ('user', 'app', 'user_app') THEN
        RAISE EXCEPTION 'gost_data_volume: неизвестная группировка "%" (допустимо: user, app, user_app)', p_group_by;
    END IF;

    RETURN QUERY
    SELECT g.k, g.queries, g.rows_total, g.bytes_total, g.total_ms
    FROM (
        SELECT CASE p_group_by
                   WHEN 'user'     THEN coalesce(l.user_name, '-')
                   WHEN 'app'      THEN coalesce(l.application_name, '-')
                   WHEN 'user_app' THEN coalesce(l.user_name, '-') || ' / ' || coalesce(l.application_name, '-')
               END                                  AS k,
               count(*)::bigint                     AS queries,
               sum(l.rows_affected)::bigint         AS rows_total,
               sum(l.result_size)::bigint           AS bytes_total,
               sum(l.duration_ms)                   AS total_ms
        FROM query_execution_log l
        WHERE l.finished_at >= p_since
          AND l.finished_at <  p_until
          AND (p_user IS NULL OR l.user_name = p_user)
          AND (p_app  IS NULL OR l.application_name = p_app)
        GROUP BY 1
    ) g
    ORDER BY coalesce(g.rows_total, 0) DESC, g.queries DESC, g.k
    LIMIT p_limit;
END
$$;

-- Удаление записей старше заданного срока. Возвращает число удалённых строк.
CREATE OR REPLACE FUNCTION gost_purge(p_older_than interval)
RETURNS bigint
LANGUAGE plpgsql
AS $$
DECLARE
    n bigint;
BEGIN
    IF p_older_than <= interval '0' THEN
        RAISE EXCEPTION 'gost_purge: срок должен быть положительным';
    END IF;

    DELETE FROM query_execution_log WHERE finished_at < now() - p_older_than;
    GET DIAGNOSTICS n = ROW_COUNT;
    RETURN n;
END
$$;
