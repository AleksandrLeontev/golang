# Аналог rake-задач: make db-setup ~ rails db:setup
.PHONY: run run-pdf-generator build generate css css-watch db-create db-migrate db-seed db-setup db-drop db-reset

TAILWINDCSS_VERSION := 4.3.5
TAILWINDCSS := bin/tailwindcss
TAILWINDCSS_OS := $(shell uname -s | tr '[:upper:]' '[:lower:]' | sed 's/darwin/macos/')
TAILWINDCSS_ARCH := $(shell uname -m | sed -e 's/x86_64/x64/' -e 's/amd64/x64/' -e 's/aarch64/arm64/')
TAILWINDCSS_PLATFORM := $(TAILWINDCSS_OS)-$(TAILWINDCSS_ARCH)
TAILWINDCSS_URL := https://github.com/tailwindlabs/tailwindcss/releases/download/v$(TAILWINDCSS_VERSION)/tailwindcss-$(TAILWINDCSS_PLATFORM)

run:
	go run ./cmd/server

run-pdf-generator:
	go run ./cmd/pdf-generator

build:
	go build -o bin/golang ./cmd/server
	go build -o bin/pdf-generator ./cmd/pdf-generator

# Генерация типизированных запросов из internal/db/queries (sqlc.yaml).
# Запускать после любого изменения миграций или .sql-запросов.
generate:
	go tool sqlc generate
	$(MAKE) css

$(TAILWINDCSS):
	mkdir -p bin
	curl -fsSL "$(TAILWINDCSS_URL)" -o "$@.download"
	chmod +x "$@.download"
	mv "$@.download" "$@"

css: $(TAILWINDCSS)
	$(TAILWINDCSS) -i ./web/static/input.css -o ./web/static/style.css --minify

css-watch: $(TAILWINDCSS)
	$(TAILWINDCSS) -i ./web/static/input.css -o ./web/static/style.css --watch

db-create:
	go run ./cmd/db create

db-migrate:
	go run ./cmd/db migrate

db-seed:
	go run ./cmd/db seed

db-setup:
	go run ./cmd/db setup

db-drop:
	go run ./cmd/db drop

db-reset:
	go run ./cmd/db reset
