# Сессия 2026-11-17: перенос gin-demo в корень, .env, миграции, db CLI

> Снапшот контекста диалога с AI-ассистентом. Назначение: поднять этот файл
> на другом компе / в новой сессии и продолжить с того же места.

## Кто я

Александр (Alex), Ruby-разработчик с 15-летним опытом (Senior). Изучаю Go:
хочу разобраться в самом языке, идиомах, лучших подходах, фреймворках.
База по PostgreSQL, сетям, web есть. Объяснения полезны через аналогии с Rails.

## Проект

`gin-demo` — учебный pet-project: сервер на **Gin** + **pgx/v5** (Postgres) +
**JWT** (access/refresh) + server-side шаблоны (html/template). Функционал:
регистрация/логин (форма и JSON API), CRUD задач, привязанных к пользователю.
Модуль в go.mod: `module gin-demo`, Go 1.27.

### Структура

```
cmd/
  server/main.go        # HTTP-сервер (точка входа)
  db/main.go            # CLI управления базой (аналог rake db:*)
internal/
  config/config.go      # конфиг из окружения + .env (godotenv)
  db/
    db.go               # Connect (pgxpool)
    migrate.go          # миграции через goose (embed FS)
    manage.go           # EnsureDatabase / DropDatabase
    seed.go             # дефолтные users + tasks
    migrations/
      00001_init.sql    # users, tasks, refresh_tokens (-- +goose Up/Down)
  httpapi/              # роуты и хендлеры (Gin): pages + REST API /auth, /api
  auth/                 # bcrypt, JWT access, refresh tokens в БД (ротация)
  user/, task/          # сторы (CRUD, запросы скоуплены по user_id)
web/                    # templates + static
Makefile                # run, build, db-*
.env                    # локальные секреты (в .gitignore!)
.env.example            # шаблон для коммита
docs/ai-context/        # вот эти снапшоты
```

## Что сделано в этой сессии

### 1. Перенос gin-demo в корень репозитория
Раньше код лежал в подпапке `gin-demo/`, в корне был шаблонный GoLand
`main.go` («Hello world») и отдельный `go.mod`. Всё перенесено в корень через
`git mv` (история сохранена, git видит renames), шаблонные файлы удалены.
Из репозитория убран скомпилированный бинарник `gin-demo` (~30 МБ) —
добавлен в `.gitignore` (`/gin-demo`, `/bin/`).

### 2. Env-конфиг — `github.com/joho/godotenv`
Аналог гема dotenv. `config.Load()` читает `.env` (через `sync.OnceFunc`),
переменные: `PORT`, `DB_HOST/PORT/USER/PASSWORD/NAME/SSLMODE`,
`DATABASE_URL` (опциональный override), `JWT_SECRET`, `SESSION_SECRET`.
Логин/пароль к БД прописываются в `.env`. Сейчас: `DB_USER=aleksandrleontev`,
пароль пустой (локальный trust-auth).
`DBConfig.URL(dbName)` собирает postgres:// строку с URL-экранированием —
нужно, чтобы db CLI мог подключаться к служебной базе `postgres`.

### 3. Миграции — `github.com/pressly/goose/v3`
Встроенная `CREATE TABLE IF NOT EXISTS` из `db.go` вынесена в версионную
миграцию `internal/db/migrations/00001_init.sql` (секции `-- +goose Up/Down`).
Goose ведёт таблицу `goose_db_version`, накатывает только новые.
Файлы встраиваются в бинарник через `//go:embed`.
ВАЖНО: сервер **больше не мигрирует при старте** — миграции явные, как в Rails.

### 4. CLI `cmd/db` — аналог rails db:*
`go run ./cmd/db <cmd>` или `make db-<cmd>`:

| команда  | rails-аналог    | что делает |
|----------|-----------------|------------|
| setup    | db:setup        | create + migrate + seed |
| create   | db:create       | создать БД, если нет |
| migrate  | db:migrate      | накатить новые миграции |
| seed     | db:seed         | залить дефолтные данные |
| drop     | db:drop         | удалить БД (перед этим гасит подключения) |
| reset    | db:reset        | drop + setup |

### 5. Seed
`demo@example.com` (3 задачи) и `alex@example.com` (2 задачи),
пароль у обоих `password123`, в БД — bcrypt-хэш (тот же `auth.HashPassword`).
Идемпотентно: если users уже есть — пропускает.

### 6. Проверено вживую
`db setup`: база `gindemo` создана, миграция 00001 применена, сиды залиты.
Сервер: `GET /` → 200, `POST /auth/login` demo@example.com → JWT OK.

## Состояние git

На момент снапшота ВСЕ изменения сессии **в staged, но НЕ закоммичены**
(ренеймы gin-demo/* → корень, новые cmd/db, manage.go, migrate.go, seed.go,
Makefile, .env.example, правки config/go.mod/README/.gitignore).
Последний коммит: `dd44c0d [DEMO] GIN + Auth`.
→ Перед переносом на другой комп: закоммитить и запушить!
`.env` не коммитится — на другой машине сделать `cp .env.example .env`
и прописать свой `DB_USER`/`DB_PASSWORD`.

## Быстрый старт на новой машине

```bash
git clone <repo> && cd golang
cp .env.example .env       # поправить DB_USER/DB_PASSWORD
make db-setup              # создать базу, миграции, сиды
make run                   # http://localhost:8080
# логин: demo@example.com / password123
```

## Обсуждение: память Go vs Rails

Профиль этого Go-приложения: heap ~30 МБ (RSS ~40–60 МБ).
Rails с тем же функционалом: один Puma-воркер ~120–180 МБ RSS
(dev-режим ~150–250 МБ), т.е. в 3–6 раз больше. Причины: интерпретатор,
~40 байт служебных данных на каждый Ruby-объект, метаданные ActiveRecord.
Практический вывод: Go-сервис живёт в контейнере 128 МБ, Rails обычно
выделяют 512 МБ с запасом.

## Идеи на следующие шаги (не начато)

- Переименовать модуль `gin-demo` → `github.com/<ник>/gin-demo`
  (правка go.mod + префиксов импортов) — ассистент предлагал, решение за мной
- Честный бенчмарк памяти: минимальное Rails-приложение с тем же CRUD,
  замер RSS обоих под нагрузкой (hey/wrk) — ассистент предлагал
- Коммит + пуш текущих изменений
