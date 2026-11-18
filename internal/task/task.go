package task

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"golang/internal/db/dbgen"
)

// Task — доменная модель. Реально это тип, сгенерированный sqlc из схемы
// базы (internal/db/dbgen), поэтому поля всегда совпадают с таблицей tasks.
type Task = dbgen.Task

var ErrNotFound = errors.New("task not found")

// Store — тонкая обёртка над сгенерированными запросами: маппит ошибки
// Postgres на доменные (ErrNotFound), чтобы хендлеры не зависели от
// деталей драйвера.
type Store struct {
	queries *dbgen.Queries
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{queries: dbgen.New(pool)}
}

func (store *Store) List(context context.Context, userID int64) ([]Task, error) {
	return store.queries.ListTasksByUserID(context, userID)
}

func (store *Store) Get(context context.Context, userID, id int64) (*Task, error) {
	task, err := store.queries.GetTask(context, dbgen.GetTaskParams{ID: id, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &task, nil
}

func (store *Store) Create(context context.Context, userID int64, title string) (*Task, error) {
	task, err := store.queries.CreateTask(context, dbgen.CreateTaskParams{UserID: userID, Title: title})
	if err != nil {
		return nil, err
	}
	return &task, nil
}

func (store *Store) Update(context context.Context, userID, id int64, title string, done bool) (*Task, error) {
	task, err := store.queries.UpdateTask(context, dbgen.UpdateTaskParams{
		ID:     id,
		UserID: userID,
		Title:  title,
		Done:   done,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &task, nil
}

func (store *Store) Delete(context context.Context, userID, id int64) error {
	rowsAffected, err := store.queries.DeleteTask(context, dbgen.DeleteTaskParams{ID: id, UserID: userID})
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
