package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"gin-demo/internal/config"
)

// maintenanceDB — служебная база, которая есть в любом Postgres.
// Подключаемся к ней, чтобы создать/удалить нашу рабочую базу.
const maintenanceDB = "postgres"

// EnsureDatabase создаёт базу cfg.Name, если её ещё нет.
// Возвращает created=true, если база была создана. Аналог rails db:create.
func EnsureDatabase(ctx context.Context, cfg config.DBConfig) (created bool, err error) {
	conn, err := pgx.Connect(ctx, cfg.URL(maintenanceDB))
	if err != nil {
		return false, fmt.Errorf("connect to maintenance database %q: %w", maintenanceDB, err)
	}
	defer conn.Close(ctx)

	var exists bool
	err = conn.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname = $1)`, cfg.Name).Scan(&exists)
	if err != nil {
		return false, err
	}
	if exists {
		return false, nil
	}

	// CREATE DATABASE не умеет параметры ($1) для идентификаторов,
	// поэтому экранируем имя через pgx.Identifier.
	_, err = conn.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{cfg.Name}.Sanitize())
	if err != nil {
		return false, err
	}
	return true, nil
}

// DropDatabase удаляет базу cfg.Name вместе со всеми данными. Аналог rails db:drop.
func DropDatabase(ctx context.Context, cfg config.DBConfig) error {
	conn, err := pgx.Connect(ctx, cfg.URL(maintenanceDB))
	if err != nil {
		return fmt.Errorf("connect to maintenance database %q: %w", maintenanceDB, err)
	}
	defer conn.Close(ctx)

	// Postgres не даст удалить базу, пока к ней есть подключения, — гасим их.
	if _, err := conn.Exec(ctx,
		`SELECT pg_terminate_backend(pid)
		 FROM pg_stat_activity
		 WHERE datname = $1 AND pid <> pg_backend_pid()`, cfg.Name); err != nil {
		return err
	}

	_, err = conn.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{cfg.Name}.Sanitize())
	return err
}
