package main

import (
	"context"
	"log/slog"
	"os"

	"golang/internal/config"
	"golang/internal/db"
	"golang/internal/httpapi"
	"golang/internal/logging"
	"golang/internal/messaging"
)

func main() {
	appConfig := config.Load()

	logger := logging.New(appConfig)
	slog.SetDefault(logger)

	// Подсветка SQL имеет смысл только в текстовом формате логов (debug):
	// в JSON-логах release ANSI-коды — мусор для агрегаторов.
	var connectOptions []db.Option
	if appConfig.GinMode == "debug" {
		connectOptions = append(connectOptions, db.WithSQLSyntaxHighlight())
	}
	pool, err := db.Connect(context.Background(), appConfig.DatabaseURL, logger, connectOptions...)
	if err != nil {
		logger.Error("connect to database", "error", err,
			"hint", "run `go run ./cmd/db setup` first (аналог rails db:setup)")
		os.Exit(1)
	}
	defer pool.Close()

	publisher, err := messaging.NewTaskPublisher(appConfig.AMQPURL)
	if err != nil {
		logger.Error("connect to RabbitMQ", "error", err)
		os.Exit(1)
	}
	defer publisher.Close()

	server := httpapi.NewServer(appConfig, pool, logger, publisher)
	logger.Info("listening", "addr", "http://localhost:"+appConfig.Port)
	if err := server.Run(":" + appConfig.Port); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
