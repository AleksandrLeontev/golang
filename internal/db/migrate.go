package db

import (
	"database/sql"
	"embed"
	"fmt"

	// stdlib регистрирует pgx как драйвер database/sql — его использует goose.
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Migrate накатывает все ещё не применённые миграции из internal/db/migrations.
// Аналог rails db:migrate. Goose сам ведёт таблицу goose_db_version,
// поэтому повторный запуск безопасен (как и в Rails).
func Migrate(databaseURL string) error {
	database, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return err
	}
	defer database.Close()

	goose.SetBaseFS(migrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	if err := goose.Up(database, "migrations"); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}
