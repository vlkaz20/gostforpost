# gost — расширенная статистика PostgreSQL поверх pg_stat_statements

Две части:

* **библиотека `gost`** — подключается к приложению на `pgx v5`, перехватывает
  запросы через `pgx.QueryTracer` и складывает **медленные** и **ошибочные**
  выполнения в таблицу `query_execution_log`;
* **CLI `gst`** — создаёт таблицу, выполняет запросы через трассированный пул и
  строит отчёты: топ медленных, частота ошибок, объём по пользователям и
  приложениям.

## Установка
go install github.com/vlkaz20/gostforpost@latest


## Быстрый старт

```bash
export DATABASE_URL="postgres://user:pass@localhost:5432/mydb"
gst init                                   # создаёт таблицу, проверяет pg_stat_statements
gst exec "SELECT * FROM users LIMIT 10"    # выполнит и запишет (если медленно/ошибка)
gst top --since 1h                         # топ медленных за час
gst errors --since 24h                     # частота ошибок
gst usage --since 7d                       # объём строк по user/application_name
gst stat --filter users --limit 10         # прямой pg_stat_statements
gst purge --older-than 30d                 # удалить старое