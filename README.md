# gost — расширенная статистика PostgreSQL поверх pg_stat_statements

Две части:

* **библиотека `gost`** — подключается к приложению на `pgx v5`, перехватывает
  запросы через `pgx.QueryTracer` и пишет **каждое** выполнение (время, строки,
  статус, SQLSTATE, пользователь, `application_name`, PID сессии) в таблицу
  `query_execution_log`. Запись идёт в фоне: очередь в памяти + пакетная вставка,
  приложение не ждёт базу. Если очередь переполнена, записи отбрасываются и
  считаются (`Store.Dropped()`);
* **CLI `gst`** — создаёт таблицу и SQL-функции отчётов, выполняет запросы через
  трассированный пул и строит отчёты: топ медленных, частота ошибок, объём по
  пользователям и приложениям.

## Установка

```bash
go install github.com/vlkaz20/gostforpost@latest
```

## Быстрый старт

```bash
export DATABASE_URL="postgres://user:pass@localhost:5432/mydb"
gst init                                   # таблица + функции gost_*, проверка pg_stat_statements
gst exec "SELECT * FROM users LIMIT 10"    # выполнит и запишет в журнал
gst top --since 1h --sort max              # топ запросов за час (total | mean | max | calls)
gst errors --since 24h --group-by sqlstate # частота ошибок (sqlstate | user | app | query)
gst usage --since 7d --group-by user_app   # объём строк (user | app | user_app)
gst stat --filter users --limit 10         # прямой pg_stat_statements
gst purge --older-than 30d                 # удалить старое
```

`--json` переключает вывод на JSON. Без `DATABASE_URL` и `PG*` недостающие
параметры спрашиваются интерактивно (на диск ничего не пишется).

Отчёты — это обычные SQL-функции (`internal/schema/functions.sql`), их можно
вызывать из psql: `SELECT * FROM gost_top_queries(now() - interval '1 hour')`.

## Библиотека

```go
logPool, _ := pgxpool.New(ctx, dsn)                  // пул для записи журнала — БЕЗ трассера
store := gost.NewStore(logPool)
defer store.Close(ctx)                               // дожидается записи очереди

cfg, _ := pgxpool.ParseConfig(dsn)
cfg.ConnConfig.Tracer = gost.NewTracer(store, gost.TracerOptions{})
appPool, _ := pgxpool.NewWithConfig(ctx, cfg)
```

## Безопасность

* По умолчанию хранится только SHA-256 текста запроса; текст включается явно
  (`TracerOptions{LogText: true}` или `GOST_LOG_TEXT=1`). Значения bind-параметров
  в трассер не попадают. Хеш не шифрование: короткие значения, вставленные в SQL
  литералами, можно подобрать — используйте параметры.
* Пока текст не включён, из `error_message` убираются значения, которые сервер
  вставляет в сообщения (`invalid input syntax for type integer: "..."`).

## Тесты

```bash
go test ./...
GOST_TEST_DSN="postgres://user:pass@localhost:5432/testdb" go test -tags=integration ./...
GOST_TEST_DSN=... go test -tags=integration -run x -bench . ./test/ ./gost/
```
