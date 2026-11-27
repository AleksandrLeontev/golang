package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"golang/internal/config"
	"golang/internal/db"
	"golang/internal/logging"
	"golang/internal/messaging"
	"golang/internal/pdfgenerator"
	"golang/internal/task"
)

func main() {
	appConfig := config.Load()
	logger := logging.New(appConfig)
	slog.SetDefault(logger)

	parentContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var connectOptions []db.Option
	if appConfig.GinMode == "debug" {
		connectOptions = append(connectOptions, db.WithSQLSyntaxHighlight())
	}
	pool, err := db.Connect(parentContext, appConfig.DatabaseURL, logger, connectOptions...)
	if err != nil {
		logger.Error("connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	taskStore := task.NewStore(pool)
	generator := pdfgenerator.New(taskStore, appConfig.PDFDirectory)
	if err := messaging.RunTaskPDFConsumer(parentContext, appConfig.AMQPURL, generator, logger); err != nil {
		logger.Error("PDF generator stopped", "error", err)
		os.Exit(1)
	}
}
