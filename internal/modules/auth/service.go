package auth

import (
	"context"
	"errors"

	"github.com/ganiramadhan/starter-go/internal/domain"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type Service interface {
	Login(ctx context.Context, req LoginInput) (*Result, error)
	Register(ctx context.Context, req RegisterInput) (*Result, error)
	ChangePassword(ctx context.Context, userID uuid.UUID, req ChangePasswordInput) error
}

type service struct {
	users domain.UserRepository
	jwt   TokenIssuer
}

type TokenIssuer interface {
	Generate(uuid.UUID, string, string, int64) (string, error)
}

func NewService(users domain.UserRepository, j TokenIssuer) Service {
	return &service{users: users, jwt: j}
}

func (s *service) Login(ctx context.Context, req LoginInput) (*Result, error) {
	u, err := s.users.FindByEmail(ctx, req.Email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrInvalidCredentials
		}
		return nil, err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(req.Password)); err != nil {
		return nil, domain.ErrInvalidCredentials
	}
	token, err := s.jwt.Generate(u.ID, u.Email, u.Role, u.TokenVersion)
	if err != nil {
		return nil, err
	}
	return &Result{
		Token: token,
		User:  UserResult{ID: u.ID, Name: u.Name, Email: u.Email, Role: u.Role},
	}, nil
}

func (s *service) Register(ctx context.Context, req RegisterInput) (*Result, error) {
	if existing, err := s.users.FindByEmail(ctx, req.Email); err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	} else if existing != nil {
		return nil, domain.ErrAlreadyExists
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	u := domain.User{
		Name:     req.Name,
		Email:    req.Email,
		Password: string(hashed),
		Role:     "user",
	}
	if err := s.users.Create(ctx, &u); err != nil {
		return nil, err
	}
	token, err := s.jwt.Generate(u.ID, u.Email, u.Role, u.TokenVersion)
	if err != nil {
		return nil, err
	}
	return &Result{
		Token: token,
		User:  UserResult{ID: u.ID, Name: u.Name, Email: u.Email, Role: u.Role},
	}, nil
}

func (s *service) ChangePassword(ctx context.Context, userID uuid.UUID, req ChangePasswordInput) error {
	u, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(req.CurrentPassword)); err != nil {
		return domain.ErrInvalidCredentials
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	u.Password = string(hashed)
	u.TokenVersion++
	return s.users.Update(ctx, u)
}
