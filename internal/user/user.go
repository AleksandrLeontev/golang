package user

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"golang/internal/db/dbgen"
)

// User — доменная модель. Реально это тип, сгенерированный sqlc из схемы
// базы (internal/db/dbgen), поэтому поля всегда совпадают с таблицей users.
type User = dbgen.User

var (
	ErrNotFound   = errors.New("user not found")
	ErrEmailTaken = errors.New("email already registered")
)

// Store — тонкая обёртка над сгенерированными запросами: маппит ошибки
// Postgres на доменные (ErrNotFound, ErrEmailTaken), чтобы хендлеры не
// зависели от деталей драйвера.
type Store struct {
	queries *dbgen.Queries
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{queries: dbgen.New(pool)}
}

func (store *Store) Create(context context.Context, email, passwordHash string) (*User, error) {
	user, err := store.queries.CreateUser(context, dbgen.CreateUserParams{
		Email:        email,
		PasswordHash: passwordHash,
	})
	if err != nil {
		var pgError *pgconn.PgError
		if errors.As(err, &pgError) && pgError.Code == "23505" { // unique_violation
			return nil, ErrEmailTaken
		}
		return nil, err
	}
	return &user, nil
}

func (store *Store) ByEmail(context context.Context, email string) (*User, error) {
	user, err := store.queries.GetUserByEmail(context, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (store *Store) ByID(context context.Context, id int64) (*User, error) {
	user, err := store.queries.GetUserByID(context, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}
