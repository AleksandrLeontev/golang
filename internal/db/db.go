package db

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// connectSettings — настройки Connect, задаются через Option.
type connectSettings struct {
	highlighter *sqlHighlighter
}

// Option настраивает поведение Connect.
type Option func(*connectSettings)

// WithSQLSyntaxHighlight включает ANSI-подсветку SQL-синтаксиса в логах
// запросов. Подсветка имеет смысл только вместе с текстовым форматом логов
// (GIN_MODE=debug): ANSI-коды в JSON-логах release-режима — мусор для
// агрегаторов вроде Loki или Cloud Logging.
func WithSQLSyntaxHighlight() Option {
	return func(settings *connectSettings) {
		settings.highlighter = newSQLHighlighter()
	}
}

// Connect открывает пул соединений и подключает трейсер pgx: каждый
// SQL-запрос попадает в общий лог с текстом запроса и длительностью
// выполнения (см. tracer.go).
func Connect(parentContext context.Context, url string, logger *slog.Logger, options ...Option) (*pgxpool.Pool, error) {
	settings := &connectSettings{}
	for _, option := range options {
		option(settings)
	}

	poolConfig, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	poolConfig.ConnConfig.Tracer = newSlogQueryTracer(logger, settings.highlighter)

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
