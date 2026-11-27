package agent

import (
	"context"

	"golang/internal/auth"
	"golang/internal/db/dbgen"
)

type Service struct {
	store *Store
}

func NewService(store *Store) *Service {
	return &Service{store: store}
}

func (service *Service) Create(
	context context.Context,
	email string,
	password string,
	role dbgen.AgentRole,
) (*Agent, error) {
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	return service.store.Create(context, email, passwordHash, role)
}

func (service *Service) Authenticate(context context.Context, email, password string) (*Agent, error) {
	foundAgent, err := service.store.ByEmail(context, email)
	if err != nil || !auth.CheckPassword(foundAgent.PasswordHash, password) {
		return nil, auth.ErrInvalidCredentials
	}
	return foundAgent, nil
}
