package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"golang/internal/auth"
	"golang/internal/db/dbgen"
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
func Seed(context context.Context, pool *pgxpool.Pool) error {
	queries := dbgen.New(pool)

	count, err := queries.CountUsers(context)
	if err != nil {
		return err
	}
	if count > 0 {
		fmt.Println("seed: users already exist, skipping")
		return nil
	}

	for _, user := range seedUsers {
		// Пароль храним как bcrypt-хэш — точно так же, как при регистрации.
		hash, err := auth.HashPassword(user.password)
		if err != nil {
			return err
		}

		createdUser, err := queries.CreateUser(context, dbgen.CreateUserParams{
			Email:        user.email,
			PasswordHash: hash,
		})
		if err != nil {
			return fmt.Errorf("seed user %s: %w", user.email, err)
		}

		for _, title := range user.tasks {
			if _, err := queries.CreateTask(context, dbgen.CreateTaskParams{
				UserID: createdUser.ID,
				Title:  title,
			}); err != nil {
				return fmt.Errorf("seed task %q: %w", title, err)
			}
		}
		fmt.Printf("seed: created %s (password: %s) with %d tasks\n",
			user.email, user.password, len(user.tasks))
	}
	return nil
}
