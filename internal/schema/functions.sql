-- Функции отчётов GoST. Все принимают окно времени [p_since, p_until) по started_at
-- и необязательные фильтры по пользователю и application_name.
-- Функции SECURITY INVOKER: доступ определяется правами на query_execution_log.
-- Запросы группируются по query_hash; query_text пуст, если текст не логировался.

-- Сигнатуры могли измениться между версиями, а CREATE OR REPLACE не умеет менять
-- тип результата, поэтому старые версии удаляются заранее.
DROP FUNCTION IF EXISTS gost_top_queries(timestamptz, timestamptz, text, text, integer, text);
DROP FUNCTION IF EXISTS gost_error_stats(timestamptz, timestamptz, text, text, text, integer);
DROP FUNCTION IF EXISTS gost_data_volume(timestamptz, timestamptz, text, text, text, integer);

-- Топ запросов по времени выполнения (учитываются и успешные, и завершившиеся ошибкой:
-- запрос, оборванный по statement_timeout, как раз самый интересный).
-- p_sort: total | mean | max | calls.
CREATE OR REPLACE FUNCTION gost_top_queries(
    p_since timestamptz DEFAULT now() - interval '1 day',
    p_until timestamptz DEFAULT now(),
    p_user  text        DEFAULT NULL,
    p_app   text        DEFAULT NULL,
    p_limit integer     DEFAULT 20,
    p_sort  text        DEFAULT 'total'
)
RETURNS TABLE (
    query_hash text,
    calls      bigint,
    errors     bigint,
    total_ms   double precision,
    mean_ms    double precision,
    max_ms     double precision,
    rows_total bigint,
    query_text text
)
LANGUAGE plpgsql STABLE
AS $$
#variable_conflict use_column
BEGIN
    IF p_sort NOT IN ('total', 'mean', 'max', 'calls') THEN
        RAISE EXCEPTION 'gost_top_queries: неизвестная сортировка "%" (допустимо: total, mean, max, calls)', p_sort;
    END IF;

    RETURN QUERY
    SELECT s.query_hash, s.calls, s.errors, s.total_ms, s.mean_ms, s.max_ms, s.rows_total, s.query_text
    FROM (
        SELECT l.query_hash                                      AS query_hash,
               count(*)::bigint                                  AS calls,
               count(*) FILTER (WHERE l.status = 'error')::bigint AS errors,
               sum(l.duration_ms)                                AS total_ms,
               avg(l.duration_ms)                                AS mean_ms,
               max(l.duration_ms)                                AS max_ms,
               sum(l.rows_affected)::bigint                      AS rows_total,
               max(l.query_text)                                 AS query_text
        FROM query_execution_log l
        WHERE l.started_at >= p_since
          AND l.started_at <  p_until
          AND (p_user IS NULL OR l.user_name = p_user)
          AND (p_app  IS NULL OR l.application_name = p_app)
        GROUP BY l.query_hash
    ) s
    ORDER BY CASE p_sort
                 WHEN 'total' THEN s.total_ms
                 WHEN 'mean'  THEN s.mean_ms
                 WHEN 'max'   THEN s.max_ms
                 WHEN 'calls' THEN s.calls::double precision
             END DESC NULLS LAST,
             s.query_hash
    LIMIT p_limit;
END
$$;

-- Частота ошибок.
-- p_group_by: sqlstate | user | app | query.
-- Показываются только группы, где есть ошибки. total и error_pct (доля ошибок среди
-- всех записей группы) не считаются для группировки по sqlstate.
-- При группировке по query ключ группы — query_hash, текст виден в sample_query.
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
    sample_message text,
    sample_query   text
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
           g.sample,
           g.sample_query
    FROM (
        SELECT CASE p_group_by
                   WHEN 'sqlstate' THEN coalesce(l.sqlstate, '-')
                   WHEN 'user'     THEN coalesce(l.user_name, '-')
                   WHEN 'app'      THEN coalesce(l.application_name, '-')
                   WHEN 'query'    THEN l.query_hash
               END                                                         AS k,
               count(*) FILTER (WHERE l.status = 'error')::bigint          AS errors,
               count(*)::bigint                                            AS total,
               max(l.started_at) FILTER (WHERE l.status = 'error')         AS last_at,
               max(l.error_message) FILTER (WHERE l.status = 'error')      AS sample,
               max(l.query_text) FILTER (WHERE l.status = 'error')         AS sample_query
        FROM query_execution_log l
        WHERE l.started_at >= p_since
          AND l.started_at <  p_until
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
-- rows_total — сумма rows_affected (для SELECT это число возвращённых строк).
CREATE OR REPLACE FUNCTION gost_data_volume(
    p_since    timestamptz DEFAULT now() - interval '1 day',
    p_until    timestamptz DEFAULT now(),
    p_user     text        DEFAULT NULL,
    p_app      text        DEFAULT NULL,
    p_group_by text        DEFAULT 'user_app',
    p_limit    integer     DEFAULT 20
)
RETURNS TABLE (
    group_key  text,
    queries    bigint,
    errors     bigint,
    rows_total bigint,
    total_ms   double precision
)
LANGUAGE plpgsql STABLE
AS $$
#variable_conflict use_column
BEGIN
    IF p_group_by NOT IN ('user', 'app', 'user_app') THEN
        RAISE EXCEPTION 'gost_data_volume: неизвестная группировка "%" (допустимо: user, app, user_app)', p_group_by;
    END IF;

    RETURN QUERY
    SELECT g.k, g.queries, g.errors, g.rows_total, g.total_ms
    FROM (
        SELECT CASE p_group_by
                   WHEN 'user'     THEN coalesce(l.user_name, '-')
                   WHEN 'app'      THEN coalesce(l.application_name, '-')
                   WHEN 'user_app' THEN coalesce(l.user_name, '-') || ' / ' || coalesce(l.application_name, '-')
               END                                                   AS k,
               count(*)::bigint                                      AS queries,
               count(*) FILTER (WHERE l.status = 'error')::bigint    AS errors,
               sum(l.rows_affected)::bigint                          AS rows_total,
               sum(l.duration_ms)                                    AS total_ms
        FROM query_execution_log l
        WHERE l.started_at >= p_since
          AND l.started_at <  p_until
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
        RAISE EXCEPTION 'gost_purge: срок должен быть положительным (получено %)', p_older_than;
    END IF;

    DELETE FROM query_execution_log WHERE started_at < now() - p_older_than;
    GET DIAGNOSTICS n = ROW_COUNT;
    RETURN n;
END
$$;
