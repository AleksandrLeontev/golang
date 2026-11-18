package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"golang/internal/config"
)

// maintenanceDB — служебная база, которая есть в любом Postgres.
// Подключаемся к ней, чтобы создать/удалить нашу рабочую базу.
const maintenanceDB = "postgres"

// EnsureDatabase создаёт базу dbConfig.Name, если её ещё нет.
// Возвращает created=true, если база была создана. Аналог rails db:create.
func EnsureDatabase(context context.Context, dbConfig config.DBConfig) (created bool, err error) {
	connection, err := pgx.Connect(context, dbConfig.URL(maintenanceDB))
	if err != nil {
		return false, fmt.Errorf("connect to maintenance database %q: %w", maintenanceDB, err)
	}
	defer connection.Close(context)

	var exists bool
	err = connection.QueryRow(context,
		`SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname = $1)`, dbConfig.Name).Scan(&exists)
	if err != nil {
		return false, err
	}
	if exists {
		return false, nil
	}

	// CREATE DATABASE не умеет параметры ($1) для идентификаторов,
	// поэтому экранируем имя через pgx.Identifier.
	_, err = connection.Exec(context, "CREATE DATABASE "+pgx.Identifier{dbConfig.Name}.Sanitize())
	if err != nil {
		return false, err
	}
	return true, nil
}

// DropDatabase удаляет базу dbConfig.Name вместе со всеми данными. Аналог rails db:drop.
func DropDatabase(context context.Context, dbConfig config.DBConfig) error {
	connection, err := pgx.Connect(context, dbConfig.URL(maintenanceDB))
	if err != nil {
		return fmt.Errorf("connect to maintenance database %q: %w", maintenanceDB, err)
	}
	defer connection.Close(context)

	// Postgres не даст удалить базу, пока к ней есть подключения, — гасим их.
	if _, err := connection.Exec(context,
		`SELECT pg_terminate_backend(pid)
		 FROM pg_stat_activity
		 WHERE datname = $1 AND pid <> pg_backend_pid()`, dbConfig.Name); err != nil {
		return err
	}

	_, err = connection.Exec(context, "DROP DATABASE IF EXISTS "+pgx.Identifier{dbConfig.Name}.Sanitize())
	return err
}
