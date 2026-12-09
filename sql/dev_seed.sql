-- Тестовые данные для ручной проверки функций (в бинарник не встраивается).
-- Запуск: psql -d <база> -f sql/schema.sql -f sql/functions.sql -f sql/dev_seed.sql
-- Повторный запуск: TRUNCATE query_execution_log;

INSERT INTO query_execution_log
    (source, query_text, user_name, application_name, finished_at, duration_ms, rows_affected,
     status, sqlstate, error_message, source_session_id, source_line_num)
VALUES
    -- библиотека: приложение shop-api
    ('lib', 'SELECT * FROM orders WHERE id = $1',          'app_user', 'shop-api', now() - interval '10 min',  10,   1,    'success', NULL, NULL, NULL, NULL),
    ('lib', 'SELECT * FROM orders WHERE id = $1',          'app_user', 'shop-api', now() - interval '20 min',  20,   1,    'success', NULL, NULL, NULL, NULL),
    ('lib', 'SELECT * FROM orders WHERE id = $1',          'app_user', 'shop-api', now() - interval '30 min',  30,   1,    'success', NULL, NULL, NULL, NULL),
    ('lib', 'SELECT * FROM orders WHERE customer_id = $1', 'app_user', 'shop-api', now() - interval '40 min',  400,  50,   'success', NULL, NULL, NULL, NULL),
    ('lib', 'SELECT * FROM orders WHERE customer_id = $1', 'app_user', 'shop-api', now() - interval '50 min',  600,  70,   'success', NULL, NULL, NULL, NULL),
    ('lib', 'UPDATE stock SET qty = qty - $1 WHERE id = $2', 'app_user', 'shop-api', now() - interval '60 min', 5,    1,    'success', NULL, NULL, NULL, NULL),
    ('lib', 'UPDATE stock SET qty = qty - $1 WHERE id = $2', 'app_user', 'shop-api', now() - interval '70 min', 7,    1,    'success', NULL, NULL, NULL, NULL),
    ('lib', 'INSERT INTO users (email) VALUES ($1)',       'app_user', 'shop-api', now() - interval '80 min',  3,    NULL, 'error',   '23505', 'duplicate key value violates unique constraint "users_email_key"', NULL, NULL),
    -- журнал сервера: ручные запросы из psql
    ('log', 'SELECT count(*) FROM big_table',              'analyst',  'psql',     now() - interval '90 min',  1500, NULL, 'success', NULL, NULL, 's1', 1),
    ('log', 'SELEC 1',                                     'analyst',  'psql',     now() - interval '95 min',  NULL, NULL, 'error',   '42601', 'syntax error at or near "SELEC"', 's1', 2),
    ('log', 'SELECT * FROM missing_table',                 'analyst',  'psql',     now() - interval '99 min',  NULL, NULL, 'error',   '42P01', 'relation "missing_table" does not exist', 's1', 3),
    -- старая запись (для проверки окна и gost_purge)
    ('lib', 'SELECT version()',                            'app_user', 'shop-api', now() - interval '3 days',  1,    1,    'success', NULL, NULL, NULL, NULL);
