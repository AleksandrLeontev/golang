package main

import (
	"context"
	"log"

	"gin-demo/internal/config"
	"gin-demo/internal/db"
	"gin-demo/internal/httpapi"
)

func main() {
	cfg := config.Load()

	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect to database: %v", err)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("run migrations: %v", err)
	}

	srv := httpapi.NewServer(cfg, pool)
	log.Printf("listening on http://localhost:%s", cfg.Port)
	if err := srv.Run(":" + cfg.Port); err != nil {
		log.Fatal(err)
	}
}
