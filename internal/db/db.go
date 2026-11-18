package db

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Connect открывает пул соединений и подключает трейсер pgx: каждый
// SQL-запрос попадает в общий лог с текстом запроса и длительностью
// выполнения (см. tracer.go).
func Connect(parentContext context.Context, url string, logger *slog.Logger) (*pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	poolConfig.ConnConfig.Tracer = newSlogQueryTracer(logger)

	pool, err := pgxpool.NewWithConfig(parentContext, poolConfig)
	if err != nil {
		return nil, err
	}

	pingContext, cancel := context.WithTimeout(parentContext, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingContext); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}
