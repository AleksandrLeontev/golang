package db

import (
	"context"
	"log/slog"
	"regexp"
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
//
// highlighter раскрашивает SQL ANSI-цветами; nil — писать текст как есть
// (см. WithSQLSyntaxHighlight).
type slogQueryTracer struct {
	logger      *slog.Logger
	highlighter *sqlHighlighter
}

func newSlogQueryTracer(logger *slog.Logger, highlighter *sqlHighlighter) *slogQueryTracer {
	return &slogQueryTracer{logger: logger, highlighter: highlighter}
}

func (tracer *slogQueryTracer) TraceQueryStart(queryContext context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	sql := collapseWhitespace(data.SQL)
	if tracer.highlighter != nil {
		sql = tracer.highlighter.highlight(sql)
	}
	return context.WithValue(queryContext, queryContextKey{}, queryStart{
		sql:     sql,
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

// sqlcHeaderPattern — служебная первая строка sqlc-запроса:
// "-- name: CreateUser :one". В логе она не нужна, а в однострочном виде
// chroma прочитала бы всё, что после "--", как один длинный комментарий.
var sqlcHeaderPattern = regexp.MustCompile(`^\s*--[^\n]*(\n|$)`)

// collapseWhitespace сжимает многострочный SQL из queries/*.sql в одну строку
// для лога (см. sqlcHeaderPattern про отрезание служебного комментария).
func collapseWhitespace(sql string) string {
	return strings.Join(strings.Fields(sqlcHeaderPattern.ReplaceAllString(sql, "")), " ")
}
