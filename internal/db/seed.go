package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"golang/internal/auth"
	"golang/internal/db/dbgen"
)

type seedUser struct {
	email    string
	password string
	tasks    []string
}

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

func Seed(context context.Context, pool *pgxpool.Pool) error {
	queries := dbgen.New(pool)
	if err := seedUsersAndTasks(context, queries); err != nil {
		return err
	}
	return seedAgentAndRouting(context, queries)
}

func seedUsersAndTasks(context context.Context, queries *dbgen.Queries) error {
	count, err := queries.CountUsers(context)
	if err != nil {
		return err
	}
	if count > 0 {
		fmt.Println("seed: users already exist, skipping")
		return nil
	}

	for _, user := range seedUsers {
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
				UserID:      createdUser.ID,
				Title:       title,
				Description: "Демонстрационная задача",
				Priority:    dbgen.TaskPriorityMedium,
			}); err != nil {
				return fmt.Errorf("seed task %q: %w", title, err)
			}
		}
		fmt.Printf("seed: created %s (password: %s) with %d tasks\n",
			user.email, user.password, len(user.tasks))
	}
	return nil
}

func seedAgentAndRouting(context context.Context, queries *dbgen.Queries) error {
	const (
		agentEmail    = "agent@example.com"
		agentPassword = "password123"
	)
	createdAgent, err := ensureAgent(context, queries, agentEmail, agentPassword, dbgen.AgentRoleAdmin)
	if err != nil {
		return err
	}
	if _, err := ensureAgent(context, queries, "admin@example.com", agentPassword, dbgen.AgentRoleAdmin); err != nil {
		return err
	}

	defaultQueue, err := queries.EnsureQueue(context, "default")
	if err != nil {
		return err
	}
	for _, priority := range []dbgen.TaskPriority{dbgen.TaskPriorityHigh, dbgen.TaskPriorityMedium, dbgen.TaskPriorityLow} {
		tag, err := queries.EnsureTag(context, "priority-"+string(priority))
		if err != nil {
			return err
		}
		if err := queries.EnsureTagAttribute(context, dbgen.EnsureTagAttributeParams{
			TagID:     tag.ID,
			Attribute: dbgen.TagAttributeCodePriority,
			Value:     string(priority),
		}); err != nil {
			return err
		}
		if err := queries.AddTagToQueue(context, dbgen.AddTagToQueueParams{
			QueueID: defaultQueue.ID,
			TagID:   tag.ID,
		}); err != nil {
			return err
		}
	}
	if err := queries.AssignAgentToQueue(context, dbgen.AssignAgentToQueueParams{
		QueueID: defaultQueue.ID,
		AgentID: createdAgent.ID,
	}); err != nil {
		return err
	}
	if err := queries.RebuildTaskTags(context); err != nil {
		return err
	}
	if err := queries.RebuildTaskQueues(context); err != nil {
		return err
	}
	fmt.Println("seed: default queue, priority tags and agent assignment are ready")
	return nil
}

func ensureAgent(
	context context.Context,
	queries *dbgen.Queries,
	email string,
	password string,
	role dbgen.AgentRole,
) (dbgen.Agent, error) {
	createdAgent, err := queries.GetAgentByEmail(context, email)
	if err == nil {
		if createdAgent.Role != role {
			return queries.UpdateAgentRole(context, dbgen.UpdateAgentRoleParams{ID: createdAgent.ID, Role: role})
		}
		return createdAgent, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return dbgen.Agent{}, err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return dbgen.Agent{}, err
	}
	createdAgent, err = queries.CreateAgent(context, dbgen.CreateAgentParams{
		Email:        email,
		PasswordHash: hash,
		Role:         role,
	})
	if err != nil {
		return dbgen.Agent{}, fmt.Errorf("seed agent: %w", err)
	}
	fmt.Printf("seed: created %s (password: %s, role: %s)\n", email, password, role)
	return createdAgent, nil
}
