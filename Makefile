# Аналог rake-задач: make db-setup ~ rails db:setup
.PHONY: run build generate db-create db-migrate db-seed db-setup db-drop db-reset

run:
	go run ./cmd/server

build:
	go build -o bin/golang ./cmd/server

# Генерация типизированных запросов из internal/db/queries (sqlc.yaml).
# Запускать после любого изменения миграций или .sql-запросов.
generate:
	go tool sqlc generate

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
