package service

import (
	"context"
	"errors"
	"time"

	"github.com/hackfeed/taskmaster/internal/auth"
	"github.com/hackfeed/taskmaster/internal/domain"
)

type Auth struct {
	users  UserRepository
	tokens *auth.TokenManager
}

func NewAuth(users UserRepository, tokens *auth.TokenManager) *Auth {
	return &Auth{users: users, tokens: tokens}
}

type RegisterInput struct {
	Email    string
	Name     string
	Password string
}

type Session struct {
	Token     string
	ExpiresAt time.Time
	User      *domain.User
}

func (s *Auth) Register(ctx context.Context, in RegisterInput) (*domain.User, error) {
	email, err := validateEmail(in.Email)
	if err != nil {
		return nil, err
	}
	name, err := validateName(in.Name)
	if err != nil {
		return nil, err
	}
	if err := validatePassword(in.Password); err != nil {
		return nil, err
	}

	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		return nil, err
	}

	user := &domain.User{Email: email, Name: name, PasswordHash: hash}
	if err := s.users.Create(ctx, user); err != nil {
		return nil, err
	}
	return user, nil
}

func (s *Auth) Login(ctx context.Context, email, password string) (*Session, error) {
	normalized, err := validateEmail(email)
	if err != nil {
		return nil, domain.ErrUnauthorized
	}

	user, err := s.users.GetByEmail(ctx, normalized)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, err
	}
	if !auth.CheckPassword(user.PasswordHash, password) {
		return nil, domain.ErrUnauthorized
	}

	token, expiresAt, err := s.tokens.Issue(user)
	if err != nil {
		return nil, err
	}
	return &Session{Token: token, ExpiresAt: expiresAt, User: user}, nil
}

func (s *Auth) UserByID(ctx context.Context, id int64) (*domain.User, error) {
	return s.users.GetByID(ctx, id)
}
