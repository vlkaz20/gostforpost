# GoST

Надстройка над `pg_stat_statements` для PostgreSQL: расширенная статистика запросов.

* пакет `gost` — библиотека для Go-приложений на pgx v5 (записывает каждое выполнение запроса);
* `gst` — CLI: установка, отчёты, прямой доступ к `pg_stat_statements`, импорт JSON-журнала сервера.

## Сборка

    go mod tidy
    go build ./cmd/gst
    go test ./...

## Состояние

Готово: таблица `query_execution_log`, единая точка записи `Writer.Submit`, SQL-функции отчётов.
В работе: `gst init`, `gst exec`, `gst top`, трассер pgx, `gst watch`.

## Проверка SQL вручную

    psql -d <база> -f sql/schema.sql -f sql/functions.sql -f sql/dev_seed.sql
    SELECT * FROM gost_top_queries();
    SELECT * FROM gost_error_stats(p_group_by => 'app');
    SELECT * FROM gost_data_volume();
    SELECT gost_purge('2 days');
