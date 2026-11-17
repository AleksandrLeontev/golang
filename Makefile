# Аналог rake-задач: make db-setup ~ rails db:setup
.PHONY: run build db-create db-migrate db-seed db-setup db-drop db-reset

run:
	go run ./cmd/server

build:
	go build -o bin/gin-demo ./cmd/server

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
