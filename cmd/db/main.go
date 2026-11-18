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
	"log/slog"
	"os"
	"time"

	"golang/internal/config"
	"golang/internal/db"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	command := os.Args[1]
	dbConfig := config.LoadDB()

	timeoutContext, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var err error
	switch command {
	case "create":
		err = create(timeoutContext, dbConfig)
	case "migrate":
		err = migrate(dbConfig)
	case "seed":
		err = seed(timeoutContext, dbConfig)
	case "setup":
		err = setup(timeoutContext, dbConfig)
	case "drop":
		err = drop(timeoutContext, dbConfig)
	case "reset":
		if err = drop(timeoutContext, dbConfig); err == nil {
			err = setup(timeoutContext, dbConfig)
		}
	case "help", "-h", "--help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", command)
		usage()
		os.Exit(1)
	}

	if err != nil {
		log.Fatalf("db %s: %v", command, err)
	}
}

func create(context context.Context, dbConfig config.DBConfig) error {
	created, err := db.EnsureDatabase(context, dbConfig)
	if err != nil {
		return err
	}
	if created {
		fmt.Printf("database %q created\n", dbConfig.Name)
	} else {
		fmt.Printf("database %q already exists\n", dbConfig.Name)
	}
	return nil
}

func migrate(dbConfig config.DBConfig) error {
	if err := db.Migrate(dbConfig.URL(dbConfig.Name)); err != nil {
		return err
	}
	fmt.Println("migrations applied")
	return nil
}

func seed(context context.Context, dbConfig config.DBConfig) error {
	pool, err := db.Connect(context, dbConfig.URL(dbConfig.Name), slog.Default())
	if err != nil {
		return err
	}
	defer pool.Close()
	return db.Seed(context, pool)
}

func setup(context context.Context, dbConfig config.DBConfig) error {
	if err := create(context, dbConfig); err != nil {
		return err
	}
	if err := migrate(dbConfig); err != nil {
		return err
	}
	return seed(context, dbConfig)
}

func drop(context context.Context, dbConfig config.DBConfig) error {
	if err := db.DropDatabase(context, dbConfig); err != nil {
		return err
	}
	fmt.Printf("database %q dropped\n", dbConfig.Name)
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
