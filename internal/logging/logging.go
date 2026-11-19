// Package logging собирает корневой структурированный логгер приложения.
//
// В production логи — это данные: их собирают агрегаторы (Loki, ELK,
// Cloud Logging), поэтому в release-режиме формат JSON. В разработке —
// человекочитаемый текст. Уровень задаётся переменной LOG_LEVEL.
package logging

import (
	"log/slog"
	"os"
	"strings"

	"github.com/lmittmann/tint"
	"github.com/mattn/go-isatty"

	"golang/internal/config"
)

// ANSI-коды для colorizeAttr. Добавляются безусловно: tint сам срезает
// escape-последовательности из значений, когда цвета выключены (NoColor),
// см. appendString в исходниках tint.
const (
	ansiReset   = "\x1b[0m"
	ansiRed     = "\x1b[31m"
	ansiGreen   = "\x1b[32m"
	ansiYellow  = "\x1b[33m"
	ansiCyan    = "\x1b[36m"
	ansiMagenta = "\x1b[35m"
	ansiDim     = "\x1b[2m"
)

// New возвращает логгер, настроенный под режим из конфига:
// debug — текстовый формат и уровень debug, release/test — JSON и уровень info.
// Явный LOG_LEVEL в конфиге переопределяет умолчание режима.
func New(appConfig *config.Config) *slog.Logger {
	level := defaultLevel(appConfig.GinMode)
	if appConfig.LogLevel != "" {
		level = parseLevel(appConfig.LogLevel)
	}

	var handler slog.Handler
	if appConfig.GinMode == "release" || appConfig.GinMode == "test" {
		handler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})
	} else {
		// tint — общепринятый обработчик slog для терминальной разработки:
		// цветные уровни, время с миллисекундами вместо полной даты,
		// тусклые атрибуты. Цвета отключаются, если stdout не терминал
		// (пайп, файл) или выставлен NO_COLOR (https://no-color.org).
		handler = tint.NewHandler(os.Stdout, &tint.Options{
			Level:       level,
			TimeFormat:  "15:04:05.000",
			NoColor:     os.Getenv("NO_COLOR") != "" || !isatty.IsTerminal(os.Stdout.Fd()),
			ReplaceAttr: colorizeAttr,
		})
	}

	return slog.New(handler)
}

// colorizeAttr — ReplaceAttr для tint: раскрашивает типовые атрибуты
// dev-логов — ошибки, HTTP-методы и статусы из slog-gin, теги команд SQL
// из трейсера pgx. Чужие ключи возвращаются без изменений.
func colorizeAttr(_ []string, attr slog.Attr) slog.Attr {
	switch attr.Key {
	case "error":
		attr.Value = slog.StringValue(paint(ansiRed, attr.Value.String()))
	case "request.method":
		attr.Value = slog.StringValue(paint(colorForHTTPMethod(attr.Value.String()), attr.Value.String()))
	case "response.status":
		attr.Value = slog.StringValue(paint(colorForHTTPStatus(attr.Value), attr.Value.String()))
	case "command_tag":
		attr.Value = slog.StringValue(paint(colorForSQLCommand(attr.Value.String()), attr.Value.String()))
	}
	return attr
}

// paint оборачивает text в ANSI-коды; пустой color — text без изменений.
func paint(color, text string) string {
	if color == "" {
		return text
	}
	return color + text + ansiReset
}

func colorForHTTPMethod(method string) string {
	switch method {
	case "GET":
		return ansiGreen
	case "HEAD", "OPTIONS":
		return ansiDim
	case "POST":
		return ansiCyan
	case "PUT", "PATCH":
		return ansiYellow
	case "DELETE":
		return ansiRed
	default:
		return ""
	}
}

func colorForHTTPStatus(value slog.Value) string {
	var status int64
	switch value.Kind() {
	case slog.KindInt64:
		status = value.Int64()
	case slog.KindUint64:
		status = int64(value.Uint64())
	default:
		return ""
	}
	switch {
	case status >= 500:
		return ansiRed
	case status >= 400:
		return ansiYellow
	case status >= 300:
		return ansiCyan
	default:
		return ansiGreen
	}
}

func colorForSQLCommand(commandTag string) string {
	switch strings.SplitN(commandTag, " ", 2)[0] {
	case "SELECT":
		return ansiGreen
	case "INSERT":
		return ansiCyan
	case "UPDATE":
		return ansiYellow
	case "DELETE":
		return ansiRed
	default:
		return ansiMagenta
	}
}

func defaultLevel(ginMode string) slog.Level {
	if ginMode == "debug" {
		return slog.LevelDebug
	}
	return slog.LevelInfo
}

func parseLevel(value string) slog.Level {
	switch strings.ToLower(value) {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
