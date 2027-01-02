package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type UserRepository interface {
	FindAll(context.Context, int, int, string) ([]User, int64, error)
	FindByID(context.Context, uuid.UUID) (*User, error)
	FindByEmail(context.Context, string) (*User, error)
	Create(context.Context, *User) error
	Update(context.Context, *User) error
	Delete(context.Context, uuid.UUID, time.Time) error
}
