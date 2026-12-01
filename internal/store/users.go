package store

import (
	"context"

	"github.com/google/uuid"
)

func (s *Postgres) UpsertUser(ctx context.Context, input UpsertUserInput) (User, error) {
	user, err := scanUser(s.pool.QueryRow(ctx, query("user_upsert"), input.InternalID, input.Name, input.AvatarURL))
	if err != nil {
		return User{}, wrap("upsert user", err)
	}
	return user, nil
}

func (s *Postgres) GetUser(ctx context.Context, internalID uuid.UUID) (User, error) {
	return scanUser(s.pool.QueryRow(ctx, query("user_get"), internalID))
}

func (s *Postgres) DeleteUser(ctx context.Context, internalID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, query("user_delete"), internalID)
	if err != nil {
		return wrap("delete user", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
