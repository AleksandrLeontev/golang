# golang pet project

Учебный проект на Go: Gin + pgx (Postgres) + JWT, server-side шаблоны и Tailwind CSS.

## Быстрый старт

```bash
cp .env.example .env   # пропиши свои DB_USER / DB_PASSWORD
make db-setup          # аналог rails db:setup: создать базу, миграции, сиды
make run               # http://localhost:8080
```

После setup можно войти под сид-пользователем: `demo@example.com` / `password123`.
Кабинет агента находится на `/agent/login`: `agent@example.com` / `password123`
(по умолчанию тоже имеет роль `admin`).
Управление Queue System доступно администратору `admin@example.com` / `password123`
в разделе `/agent/admin/queues`.

## Запуск в Docker

```bash
docker compose up --build
```

Compose поднимет PostgreSQL и RabbitMQ, выполнит создание базы, миграции и сиды,
затем запустит сервер на http://localhost:8080 и отдельный `pdf-generator`.
Настройки и секреты берутся из `.env`; без него используются значения по умолчанию
для локального запуска. Порт приложения можно изменить переменной `APP_PORT`.
Панель RabbitMQ доступна на http://localhost:15672 (`guest` / `guest`).
Внутри Compose используется адрес `rabbitmq`; при необходимости его можно заменить
переменной `COMPOSE_AMQP_URL` независимо от локального `AMQP_URL`.

Данные PostgreSQL, RabbitMQ и загруженные файлы сохраняются в named volumes между
перезапусками. Остановить контейнеры: `docker compose down`; команда
`docker compose down -v` дополнительно удалит данные базы, очереди и загрузки.

## Задачи и очереди

Пользователь создаёт задачи с описанием, изображением (JPEG/PNG/GIF до 5 МБ)
и приоритетом `low`, `medium` или `high`. В базе приоритет хранится в enum
`task_priority`. Изображения сохраняются в `UPLOAD_DIR` и доступны по `/uploads`.

Каждый атрибут в `tag_attributes` хранится отдельной строкой с `attribute`
(`title`, `description` или `priority`) и текстовым `value`. Все атрибуты тега
должны совпасть с задачей; тогда она связывается с тегом через `task_tags`. Связи `queue_tags` определяют очереди задачи,
а `queue_agents` — агентов, которые могут её получить. В кабинете агент видит
общий список, но `Get task` атомарно назначает ему только свободную задачу из
его очередей: сначала `high`, затем `medium` и `low`, внутри приоритета — по
времени создания. Только назначенный агент может завершить задачу.

Сид создаёт очередь `default`, теги трёх приоритетов и назначает на неё демо-агента.

## PDF задач

После создания задачи сервер публикует её ID в RabbitMQ. Отдельное приложение
`pdf-generator` читает событие из очереди, создаёт чёрно-белый PDF со всеми полями
задачи и записывает `task_id` и ссылку в таблицу `task_pdfs`. Файл сохраняется как
`task-<ID>.pdf` в общем каталоге загрузок. После обновления страницы у задачи
появляется кнопка «Скачать PDF».

Для локального запуска нужны PostgreSQL и RabbitMQ (строка подключения — `AMQP_URL`):

```bash
make run
make run-pdf-generator
```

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
- `cmd/pdf-generator` — consumer RabbitMQ и генератор PDF задач
- `cmd/db` — CLI для управления базой
- `internal/config` — конфиг из окружения/`.env` (godotenv)
- `internal/db` — подключение, миграции (goose), сиды
- `internal/db/migrations` — версионные SQL-миграции
- `internal/httpapi` — роуты и хендлеры (Gin)
- `internal/messaging` — AMQP-топология, publisher и consumer
- `internal/pdfgenerator` — создание PDF со встроенным Unicode-шрифтом
- `internal/{auth,user,agent,task,queue}` — доменная логика
- `web/` — шаблоны, исходный и собранный Tailwind CSS

## Tailwind CSS

Для изменения стилей используется standalone Tailwind CLI без Node.js и
`node_modules`. При первом запуске Makefile скачает его в игнорируемую `bin/`:

```bash
make css        # однократная сборка web/static/style.css
make css-watch  # пересборка при изменениях шаблонов и input.css
```

Собранный `web/static/style.css` хранится в репозитории, поэтому для обычного
`make run` даже Tailwind CLI не требуется.
