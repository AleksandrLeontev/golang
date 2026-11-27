# AGENTS.md

Правила проекта для AI-ассистентов и разработчиков.

## Стиль кода: никаких сокращений

В этом проекте сокращения в именах запрещены. Имя переменной, параметра,
поля или ресивера должно читаться полностью:

- параметр `*gin.Context` в хендлерах — всегда `context`:
  `context.JSON(http.StatusOK, tasks)`, а не `c.JSON(...)`;
- параметр stdlib `context.Context` — тоже `context`; если в теле функции
  нужен сам пакет `context` (например, `context.WithTimeout`), используй
  описательное имя: `parentContext`, `timeoutContext`, `pingContext`;
- `router`, а не `r`; `config`, а не `cfg`; `input`, а не `in`;
  `userID`, а не `uid`; `session`, а не `sess`; `server`, а не `s`;
- ресиверы методов называются полным именем типа в нижнем регистре:
  `server *Server`, `store *Store`, `service *Service`.

Исключения (общепринятые идиомы Go, а не сокращения доменных имён):
`err`, `ok`, `id`.

## Главный принцип: production-grade

Проект развиваем так, как если бы это был серьёзный production-сервис,
а не учебный пример. Это значит:

- никаких «временных костылей»: если нужна функциональность (логирование,
  трейсинг, конфиг) — подключается принятое в индустрии решение, а не
  самодельная заглушка;
- решения выбираются по консенсусу Go-сообщества для новых проектов
  (см. ниже), а не по принципу «первое попавшееся»;
- всё, что в production станет проблемой (неструктурированные логи,
  сырой SQL в коде, секреты в репозитории), исправляется сразу.

## Логирование: slog

Единственный логгер проекта — `log/slog` из stdlib (стандарт Go-сообщества
для новых проектов; zap/zerolog нужны только при доказанных проблемах
с производительностью). `log.Printf` и тем более `fmt.Println` для логов
не используем.

- корневой логгер собирается в `internal/logging` и ставится в
  `slog.SetDefault` в `cmd/server/main.go` и `cmd/pdf-generator/main.go`;
  уровень — `LOG_LEVEL`,
  формат: цветной текст (обработчик `lmittmann/tint`) в debug,
  JSON в release/test; цвета отключаются при не-TTY stdout или NO_COLOR;
  семантическая раскраска атрибутов (`error`, `request.method`,
  `response.status`, `command_tag`) — через штатный `ReplaceAttr` tint
  (`colorizeAttr` в `internal/logging`);
- HTTP-запросы логирует middleware `samber/slog-gin` (см. `setupRouter`),
  panic'и — `gin.CustomRecovery` со стектрейсом в лог;
- SQL-запросы и их длительность логирует самописный трейсер pgx
  (`internal/db/tracer.go`); в debug-режиме текст запроса подсвечивается
  ANSI-цветами через `alecthomas/chroma` (опция `db.WithSQLSyntaxHighlight`
  в `cmd/server/main.go`), в JSON-логах release подсветка отключена;
- `/health` из логов исключён — его дёргает балансировщик.

## Доступ к данным: sqlc

Сырой SQL в Go-коде запрещён. Все запросы живут в `internal/db/queries/*.sql`,
sqlc генерирует из них типизированный код в `internal/db/dbgen`
(схему берёт из goose-миграций, конфиг — `sqlc.yaml`).

- после изменения миграций или `queries/*.sql` — `make generate`;
- сгенерированное не редактируется руками;
- `Store` в доменных пакетах (`internal/user`, `internal/agent`, `internal/task`,
  `internal/queue`, `internal/auth`) — тонкая обёртка над `dbgen.Queries`:
  маппит ошибки драйвера (`pgx.ErrNoRows`, `23505`) на доменные
  (`ErrNotFound`, `ErrEmailTaken`);
- `Service` содержит сценарии приложения и бизнес-логику, координирует Store и
  другие ресурсы, но не зависит от Gin и HTTP. Простые запросы без отдельного
  сценария могут вызываться из обработчиков напрямую через Store;
- обработчики в `internal/httpapi` только разбирают HTTP-ввод, вызывают сервисы
  и формируют JSON/HTML-ответы; файловое хранилище изображений задач находится
  в `internal/task/images.go`;
- `dbgen.Queries.WithTx` — для запросов внутри транзакции.

## Конфигурация

- Режим gin задаётся переменной окружения `GIN_MODE` (`debug`, `release`,
  `test`), читается из `.env` в `internal/config`. Gin сам читает эту
  переменную при инициализации пакета — до `main()` и до загрузки `.env`,
  поэтому `httpapi.NewServer` вызывает `gin.SetMode` явно из конфига.
  В debug-режиме gin всегда печатает информационные warning'и и список
  роутов — это нормально; тишина наступает только в `release`/`test`.
- `UPLOAD_DIR` задаёт директорию загруженных изображений задач (по умолчанию
  `var/uploads/tasks`); файлы отдаются по `/uploads`, максимальный размер — 5 МБ.
- `PDF_DIR` задаёт директорию PDF задач (по умолчанию совпадает с `UPLOAD_DIR`),
  `AMQP_URL` — строку подключения к RabbitMQ. После создания задачи основное
  приложение публикует событие в durable exchange `tasks`; `cmd/pdf-generator`
  получает его из очереди `task.pdf.generation`, создаёт PDF и сохраняет ссылку
  в `task_pdfs`. Оба сервиса и RabbitMQ запускаются через `compose.yaml`.

## Frontend: Tailwind CSS

Стили пишем утилитарными классами Tailwind прямо в `web/templates`.
Самодельный CSS добавляем только для возможностей, которых нет в Tailwind.
Исходник — `web/static/input.css`, сборка — `make css`, watch-режим —
`make css-watch`. Используем standalone Tailwind CLI, который скачивается в
игнорируемую `bin/`; Node.js и `node_modules` не используются. Сгенерированный
`web/static/style.css` коммитим, поэтому CLI нужен только для разработки стилей.
