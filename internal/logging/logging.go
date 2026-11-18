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

	"golang/internal/config"
)

// New возвращает логгер, настроенный под режим из конфига:
// debug — текстовый формат и уровень debug, release/test — JSON и уровень info.
// Явный LOG_LEVEL в конфиге переопределяет умолчание режима.
func New(appConfig *config.Config) *slog.Logger {
	level := defaultLevel(appConfig.GinMode)
	if appConfig.LogLevel != "" {
		level = parseLevel(appConfig.LogLevel)
	}

	handlerOptions := &slog.HandlerOptions{Level: level}

	var handler slog.Handler
	if appConfig.GinMode == "release" || appConfig.GinMode == "test" {
		handler = slog.NewJSONHandler(os.Stdout, handlerOptions)
	} else {
		handler = slog.NewTextHandler(os.Stdout, handlerOptions)
	}

	return slog.New(handler)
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
