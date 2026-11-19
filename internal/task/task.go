package task

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"golang/internal/db/dbgen"
)

type Task = dbgen.Task

var (
	ErrNotFound = errors.New("task not found")
	ErrNoTasks  = errors.New("no tasks available")
)

type Store struct {
	pool    *pgxpool.Pool
	queries *dbgen.Queries
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, queries: dbgen.New(pool)}
}

func ValidPriority(priority string) bool {
	return priority == string(dbgen.TaskPriorityLow) ||
		priority == string(dbgen.TaskPriorityMedium) ||
		priority == string(dbgen.TaskPriorityHigh)
}

func (store *Store) List(context context.Context, userID int64) ([]Task, error) {
	return store.queries.ListTasksByUserID(context, userID)
}

func (store *Store) ListAll(context context.Context) ([]Task, error) {
	return store.queries.ListAllTasks(context)
}

func (store *Store) Get(context context.Context, userID, id int64) (*Task, error) {
	foundTask, err := store.queries.GetTask(context, dbgen.GetTaskParams{ID: id, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &foundTask, nil
}

func (store *Store) Create(
	context context.Context,
	userID int64,
	title string,
	description string,
	imageURL *string,
	priority string,
) (*Task, error) {
	transaction, err := store.pool.Begin(context)
	if err != nil {
		return nil, err
	}
	defer transaction.Rollback(context)

	createdTask, err := store.queries.WithTx(transaction).CreateTask(context, dbgen.CreateTaskParams{
		UserID:      userID,
		Title:       title,
		Description: description,
		ImageUrl:    imageURL,
		Priority:    dbgen.TaskPriority(priority),
	})
	if err != nil {
		return nil, err
	}
	if err := syncRouting(context, store.queries.WithTx(transaction), createdTask); err != nil {
		return nil, err
	}
	if err := transaction.Commit(context); err != nil {
		return nil, err
	}
	return &createdTask, nil
}

func (store *Store) Update(
	context context.Context,
	userID int64,
	id int64,
	title string,
	description string,
	imageURL *string,
	priority string,
) (*Task, error) {
	transaction, err := store.pool.Begin(context)
	if err != nil {
		return nil, err
	}
	defer transaction.Rollback(context)

	updatedTask, err := store.queries.WithTx(transaction).UpdateTask(context, dbgen.UpdateTaskParams{
		ID:          id,
		UserID:      userID,
		Title:       title,
		Description: description,
		ImageUrl:    imageURL,
		Priority:    dbgen.TaskPriority(priority),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := syncRouting(context, store.queries.WithTx(transaction), updatedTask); err != nil {
		return nil, err
	}
	if err := transaction.Commit(context); err != nil {
		return nil, err
	}
	return &updatedTask, nil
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

func (store *Store) ClaimNext(context context.Context, agentID int64) (*Task, error) {
	claimedTask, err := store.queries.ClaimNextTask(context, &agentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoTasks
	}
	if err != nil {
		return nil, err
	}
	return &claimedTask, nil
}

func (store *Store) Complete(context context.Context, agentID, id int64) (*Task, error) {
	completedTask, err := store.queries.CompleteTask(context, dbgen.CompleteTaskParams{
		ID:              id,
		AssignedAgentID: &agentID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &completedTask, nil
}

func syncRouting(context context.Context, queries *dbgen.Queries, task Task) error {
	if err := queries.DeleteTaskTags(context, task.ID); err != nil {
		return err
	}
	if err := queries.MatchTaskTags(context, dbgen.MatchTaskTagsParams{
		TaskID:          task.ID,
		TaskTitle:       task.Title,
		TaskDescription: task.Description,
		TaskPriority:    string(task.Priority),
	}); err != nil {
		return err
	}
	if err := queries.DeleteTaskQueues(context, task.ID); err != nil {
		return err
	}
	return queries.MatchTaskQueues(context, task.ID)
}
