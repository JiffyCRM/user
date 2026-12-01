package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("concurrent modification conflict")
)

type User struct {
	InternalID uuid.UUID
	Name       string
	AvatarURL  string
	CreatedAt  time.Time
	UpdatedAt  time.Time
	DeletedAt  *time.Time
}

type UpsertUserInput struct {
	InternalID uuid.UUID
	Name       string
	AvatarURL  string
}

type Store interface {
	Ping(ctx context.Context) error

	UpsertUser(ctx context.Context, input UpsertUserInput) (User, error)
	GetUser(ctx context.Context, internalID uuid.UUID) (User, error)
	DeleteUser(ctx context.Context, internalID uuid.UUID) error
}
