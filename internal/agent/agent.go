package agent

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"golang/internal/db/dbgen"
)

type Agent = dbgen.Agent

const (
	RoleAgent = dbgen.AgentRoleAgent
	RoleAdmin = dbgen.AgentRoleAdmin
)

var (
	ErrNotFound            = errors.New("agent not found")
	ErrEmailTaken          = errors.New("email already registered")
	ErrCannotChangeOwnRole = errors.New("cannot change own role")
)

type Store struct {
	queries *dbgen.Queries
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{queries: dbgen.New(pool)}
}

func ValidRole(role string) bool {
	return role == string(dbgen.AgentRoleAgent) || role == string(dbgen.AgentRoleAdmin)
}

func (store *Store) Create(context context.Context, email, passwordHash string, role dbgen.AgentRole) (*Agent, error) {
	createdAgent, err := store.queries.CreateAgent(context, dbgen.CreateAgentParams{
		Email:        email,
		PasswordHash: passwordHash,
		Role:         role,
	})
	if err != nil {
		var pgError *pgconn.PgError
		if errors.As(err, &pgError) && pgError.Code == "23505" {
			return nil, ErrEmailTaken
		}
		return nil, err
	}
	return &createdAgent, nil
}

func (store *Store) ByEmail(context context.Context, email string) (*Agent, error) {
	foundAgent, err := store.queries.GetAgentByEmail(context, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &foundAgent, nil
}

func (store *Store) ByID(context context.Context, id int64) (*Agent, error) {
	foundAgent, err := store.queries.GetAgentByID(context, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &foundAgent, nil
}

func (store *Store) List(context context.Context) ([]Agent, error) {
	return store.queries.ListAgents(context)
}

func (store *Store) ChangeRole(context context.Context, requesterID, agentID int64, role dbgen.AgentRole) (*Agent, error) {
	if requesterID == agentID {
		return nil, ErrCannotChangeOwnRole
	}
	if !ValidRole(string(role)) {
		return nil, errors.New("invalid agent role")
	}
	updatedAgent, err := store.queries.UpdateAgentRole(context, dbgen.UpdateAgentRoleParams{ID: agentID, Role: role})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &updatedAgent, nil
}
