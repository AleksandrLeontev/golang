package user

import (
	"context"

	"golang/internal/auth"
)

type Service struct {
	store *Store
}

func NewService(store *Store) *Service {
	return &Service{store: store}
}

func (service *Service) Register(context context.Context, email, password string) (*User, error) {
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	return service.store.Create(context, email, passwordHash)
}

func (service *Service) Authenticate(context context.Context, email, password string) (*User, error) {
	foundUser, err := service.store.ByEmail(context, email)
	if err != nil || !auth.CheckPassword(foundUser.PasswordHash, password) {
		return nil, auth.ErrInvalidCredentials
	}
	return foundUser, nil
}
