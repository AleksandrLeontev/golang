package db

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// queryContextKey — ключ, по которому TraceQueryStart передаёт данные
// в TraceQueryEnd (pgx вызывает оба с одним и тем же context).
type queryContextKey struct{}

type queryStart struct {
	sql     string
	args    []any
	started time.Time
}

// slogQueryTracer реализует pgx.QueryTracer: пишет каждый SQL-запрос в
// общий лог — текст запроса, длительность, тег результата (SELECT 3 и т.п.).
//
// Аргументы запроса логируются только на уровне debug: среди них могут
// быть секреты (хэши паролей, токены), которым не место в production-логах.
type slogQueryTracer struct {
	logger *slog.Logger
}

func newSlogQueryTracer(logger *slog.Logger) *slogQueryTracer {
	return &slogQueryTracer{logger: logger}
}

func (tracer *slogQueryTracer) TraceQueryStart(queryContext context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	return context.WithValue(queryContext, queryContextKey{}, queryStart{
		sql:     collapseWhitespace(data.SQL),
		args:    data.Args,
		started: time.Now(),
	})
}

func (tracer *slogQueryTracer) TraceQueryEnd(queryContext context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	started, _ := queryContext.Value(queryContextKey{}).(queryStart)

	attrs := []slog.Attr{
		slog.String("sql", started.sql),
		slog.Duration("duration", time.Since(started.started)),
		slog.String("command_tag", data.CommandTag.String()),
	}
	if tracer.logger.Enabled(queryContext, slog.LevelDebug) {
		attrs = append(attrs, slog.Any("args", started.args))
	}

	if data.Err != nil {
		tracer.logger.LogAttrs(queryContext, slog.LevelError, "SQL query failed", append(attrs, slog.Any("error", data.Err))...)
		return
	}
	tracer.logger.LogAttrs(queryContext, slog.LevelInfo, "SQL query", attrs...)
}

// collapseWhitespace сжимает многострочный SQL из queries/*.sql (вместе
// с комментарием "-- name: ..." от sqlc) в одну строку для лога.
func collapseWhitespace(sql string) string {
	return strings.Join(strings.Fields(sql), " ")
}
