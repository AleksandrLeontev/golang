// Command db — аналог rake-задач db:* из Rails.
//
//	go run ./cmd/db setup     # create + migrate + seed (аналог rails db:setup)
//	go run ./cmd/db create    # создать базу, если её нет
//	go run ./cmd/db migrate   # накатить новые миграции
//	go run ./cmd/db seed      # залить дефолтные данные
//	go run ./cmd/db drop      # удалить базу
//	go run ./cmd/db reset     # drop + setup (аналог rails db:reset)
//
// В Go принято держать такие точки входа в cmd/<имя>/ — одна папка = один бинарник.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"gin-demo/internal/config"
	"gin-demo/internal/db"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	cmd := os.Args[1]
	cfg := config.LoadDB()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var err error
	switch cmd {
	case "create":
		err = create(ctx, cfg)
	case "migrate":
		err = migrate(cfg)
	case "seed":
		err = seed(ctx, cfg)
	case "setup":
		err = setup(ctx, cfg)
	case "drop":
		err = drop(ctx, cfg)
	case "reset":
		if err = drop(ctx, cfg); err == nil {
			err = setup(ctx, cfg)
		}
	case "help", "-h", "--help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", cmd)
		usage()
		os.Exit(1)
	}

	if err != nil {
		log.Fatalf("db %s: %v", cmd, err)
	}
}

func create(ctx context.Context, cfg config.DBConfig) error {
	created, err := db.EnsureDatabase(ctx, cfg)
	if err != nil {
		return err
	}
	if created {
		fmt.Printf("database %q created\n", cfg.Name)
	} else {
		fmt.Printf("database %q already exists\n", cfg.Name)
	}
	return nil
}

func migrate(cfg config.DBConfig) error {
	if err := db.Migrate(cfg.URL(cfg.Name)); err != nil {
		return err
	}
	fmt.Println("migrations applied")
	return nil
}

func seed(ctx context.Context, cfg config.DBConfig) error {
	pool, err := db.Connect(ctx, cfg.URL(cfg.Name))
	if err != nil {
		return err
	}
	defer pool.Close()
	return db.Seed(ctx, pool)
}

func setup(ctx context.Context, cfg config.DBConfig) error {
	if err := create(ctx, cfg); err != nil {
		return err
	}
	if err := migrate(cfg); err != nil {
		return err
	}
	return seed(ctx, cfg)
}

func drop(ctx context.Context, cfg config.DBConfig) error {
	if err := db.DropDatabase(ctx, cfg); err != nil {
		return err
	}
	fmt.Printf("database %q dropped\n", cfg.Name)
	return nil
}

func usage() {
	fmt.Println(`Usage: go run ./cmd/db <command>

Commands:
  setup     create database, run migrations and seed (rails db:setup)
  create    create database if not exists (rails db:create)
  migrate   apply pending migrations (rails db:migrate)
  seed      insert default users and tasks (rails db:seed)
  drop      drop database (rails db:drop)
  reset     drop + setup (rails db:reset)`)
}
