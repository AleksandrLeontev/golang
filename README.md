# golang pet project

Учебный проект на Go: Gin + pgx (Postgres) + JWT, server-side шаблоны.

## Быстрый старт

```bash
cp .env.example .env   # пропиши свои DB_USER / DB_PASSWORD
make db-setup          # аналог rails db:setup: создать базу, миграции, сиды
make run               # http://localhost:8080
```

После setup можно войти под сид-пользователем: `demo@example.com` / `password123`.

## Команды БД (аналоги rails db:*)

| Make            | Go команда                 | Rails-аналог   |
|-----------------|----------------------------|----------------|
| `make db-setup` | `go run ./cmd/db setup`    | `rails db:setup`   |
| `make db-create` | `go run ./cmd/db create`  | `rails db:create`  |
| `make db-migrate` | `go run ./cmd/db migrate` | `rails db:migrate` |
| `make db-seed`  | `go run ./cmd/db seed`     | `rails db:seed`    |
| `make db-drop`  | `go run ./cmd/db drop`     | `rails db:drop`    |
| `make db-reset` | `go run ./cmd/db reset`    | `rails db:reset`   |

## Структура

- `cmd/server` — HTTP-сервер (точка входа)
- `cmd/db` — CLI для управления базой
- `internal/config` — конфиг из окружения/`.env` (godotenv)
- `internal/db` — подключение, миграции (goose), сиды
- `internal/db/migrations` — версионные SQL-миграции
- `internal/httpapi` — роуты и хендлеры (Gin)
- `internal/{auth,user,task}` — доменная логика
- `web/` — шаблоны и статика
