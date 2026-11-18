package main

import (
	"context"
	"log/slog"
	"os"

	"golang/internal/config"
	"golang/internal/db"
	"golang/internal/httpapi"
	"golang/internal/logging"
)

func main() {
	appConfig := config.Load()

	logger := logging.New(appConfig)
	slog.SetDefault(logger)

	pool, err := db.Connect(context.Background(), appConfig.DatabaseURL, logger)
	if err != nil {
		logger.Error("connect to database", "error", err,
			"hint", "run `go run ./cmd/db setup` first (аналог rails db:setup)")
		os.Exit(1)
	}
	defer pool.Close()

	server := httpapi.NewServer(appConfig, pool, logger)
	logger.Info("listening", "addr", "http://localhost:"+appConfig.Port)
	if err := server.Run(":" + appConfig.Port); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
