package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"gin-demo/internal/auth"
)

// seedUser — пользователь, создаваемый сидом, вместе с его задачами.
type seedUser struct {
	email    string
	password string
	tasks    []string
}

// Дефолтные пользователи для локальной разработки (аналог db/seeds.rb).
// Пароль у всех: password123.
var seedUsers = []seedUser{
	{
		email:    "demo@example.com",
		password: "password123",
		tasks: []string{
			"Изучить основы Go",
			"Разобраться с Gin",
			"Сравнить с Rails",
		},
	},
	{
		email:    "alex@example.com",
		password: "password123",
		tasks: []string{
			"Настроить окружение",
			"Написать первый endpoint",
		},
	},
}

// Seed заполняет базу демо-данными. Аналог rails db:seed.
// Идемпотентно: если пользователи уже есть — ничего не делает.
func Seed(ctx context.Context, pool *pgxpool.Pool) error {
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		fmt.Println("seed: users already exist, skipping")
		return nil
	}

	for _, su := range seedUsers {
		// Пароль храним как bcrypt-хэш — точно так же, как при регистрации.
		hash, err := auth.HashPassword(su.password)
		if err != nil {
			return err
		}

		var userID int64
		err = pool.QueryRow(ctx,
			`INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id`,
			su.email, hash).Scan(&userID)
		if err != nil {
			return fmt.Errorf("seed user %s: %w", su.email, err)
		}

		for _, title := range su.tasks {
			if _, err := pool.Exec(ctx,
				`INSERT INTO tasks (user_id, title) VALUES ($1, $2)`, userID, title); err != nil {
				return fmt.Errorf("seed task %q: %w", title, err)
			}
		}
		fmt.Printf("seed: created %s (password: %s) with %d tasks\n",
			su.email, su.password, len(su.tasks))
	}
	return nil
}
