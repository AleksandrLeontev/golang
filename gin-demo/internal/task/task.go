package task

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Task struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"-"`
	Title     string    `json:"title"`
	Done      bool      `json:"done"`
	CreatedAt time.Time `json:"created_at"`
}

var ErrNotFound = errors.New("task not found")

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Все запросы скоуплены по user_id — пользователь физически не может
// достучаться до чужих задач, даже угадав id.
func (s *Store) List(ctx context.Context, userID int64) ([]Task, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, user_id, title, done, created_at
		 FROM tasks WHERE user_id = $1 ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tasks := make([]Task, 0)
	for rows.Next() {
		var t Task
		if err := rows.Scan(&t.ID, &t.UserID, &t.Title, &t.Done, &t.CreatedAt); err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}

func (s *Store) Get(ctx context.Context, userID, id int64) (*Task, error) {
	var t Task
	err := s.pool.QueryRow(ctx,
		`SELECT id, user_id, title, done, created_at
		 FROM tasks WHERE id = $1 AND user_id = $2`, id, userID,
	).Scan(&t.ID, &t.UserID, &t.Title, &t.Done, &t.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) Create(ctx context.Context, userID int64, title string) (*Task, error) {
	var t Task
	err := s.pool.QueryRow(ctx,
		`INSERT INTO tasks (user_id, title)
		 VALUES ($1, $2)
		 RETURNING id, user_id, title, done, created_at`, userID, title,
	).Scan(&t.ID, &t.UserID, &t.Title, &t.Done, &t.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) Update(ctx context.Context, userID, id int64, title string, done bool) (*Task, error) {
	var t Task
	err := s.pool.QueryRow(ctx,
		`UPDATE tasks SET title = $3, done = $4
		 WHERE id = $1 AND user_id = $2
		 RETURNING id, user_id, title, done, created_at`, id, userID, title, done,
	).Scan(&t.ID, &t.UserID, &t.Title, &t.Done, &t.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) Delete(ctx context.Context, userID, id int64) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM tasks WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
