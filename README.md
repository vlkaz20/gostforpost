# gost — журнал выполнения запросов для приложений на pgx v5

Go-библиотека, которая встраивается в приложение на `pgx v5`, перехватывает
каждый запрос через `pgx.QueryTracer` и пишет его выполнение (время, строки,
статус, SQLSTATE, пользователь, `application_name`, PID сессии) в таблицу
`query_execution_log`. Запись идёт в фоне: очередь в памяти + пакетная вставка,
приложение не ждёт базу. Если очередь переполнена, записи отбрасываются и
считаются (`Store.Dropped()`).

```bash
go get github.com/vlkaz20/gostforpost
```

## Быстрый старт

```go
import "github.com/vlkaz20/gostforpost/gost"

cfg, _ := pgxpool.ParseConfig(dsn)

// 1. один раз: таблица + SQL-функции отчётов (идемпотентно)
admin, _ := pgxpool.NewWithConfig(ctx, cfg)
_ = gost.Install(ctx, admin)

// 2. пул приложения с трассером; журнал пишется через отдельный внутренний пул
pool, store, err := gost.Attach(ctx, cfg, gost.AttachOptions{})
if err != nil { /* ... */ }
defer store.Close(ctx) // 2) сбрасывает очередь и закрывает внутренний пул
defer pool.Close()     // 1)

pool.Exec(ctx, "SELECT ...") // попадает в query_execution_log
```

Если нужен ручной контроль (свой трассер, свой пул для записи):

```go
logPool, _ := pgxpool.New(ctx, dsn)          // пул для журнала — БЕЗ трассера
store := gost.NewStore(logPool)              // принимает любой BatchSender
cfg.ConnConfig.Tracer = gost.NewTracer(store, gost.TracerOptions{})
```

DDL можно вести своими миграциями: `gost.SchemaSQL` и `gost.FunctionsSQL` —
готовые строки с SQL.

## Таблица `query_execution_log`

`id, query_hash, query_text, user_name, application_name, session_pid,
started_at, duration_ms, rows_affected, status, sqlstate, error_message`
(DDL — `gost/sql/schema.sql`).

## Отчёты

SQL-функции (можно вызывать из psql): `gost_top_queries`, `gost_error_stats`,
`gost_data_volume`, `gost_purge`. Go-обёртки над ними:

```go
f := gost.ReportFilter{Since: time.Now().Add(-time.Hour), Limit: 10}
top, _ := gost.TopQueries(ctx, db, f, "max")      // total | mean | max | calls
errs, _ := gost.ErrorStats(ctx, db, f, "sqlstate") // sqlstate | user | app | query
vol, _ := gost.DataVolumes(ctx, db, f, "user_app") // user | app | user_app
n, _ := gost.Purge(ctx, db, 30*24*time.Hour)       // удалить старше срока
```

`db` — любой `Querier` (`*pgxpool.Pool`, `*pgx.Conn`, `pgx.Tx`); передавайте
пул **без** трассера, иначе сами отчёты попадут в журнал.

## Безопасность

* По умолчанию хранится только SHA-256 текста запроса; текст включается явно
  (`TracerOptions{LogText: true}` или `GOST_LOG_TEXT=1` через
  `TracerOptionsFromEnv`). Значения bind-параметров в трассер не попадают.
  Хеш не шифрование: короткие значения, вставленные в SQL литералами, можно
  подобрать — используйте параметры.
* Пока текст не включён, из `error_message` убираются значения, которые сервер
  вставляет в сообщения (`invalid input syntax for type integer: "..."`).
* Функции отчётов — `SECURITY INVOKER`: доступ определяется правами на таблицу.

## Ограничения

* `Attach` не заменяет уже установленный `ConnConfig.Tracer` (например,
  otelpgx) — вернёт ошибку; в этом случае объедините трассеры вручную.
* Трассируются `Exec/Query/QueryRow`. `SendBatch` и `CopyFrom` не логируются
  (для них в pgx отдельные интерфейсы трассировки).

## Тесты

```bash
go test ./...
GOST_TEST_DSN="postgres://user:pass@localhost:5432/testdb" go test -tags=integration ./gost/
GOST_TEST_DSN=... go test -tags=integration -run x -bench . ./gost/
```
