package store

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type fakeRow struct {
	values []any
	err    error
}

func (f *fakeRow) Scan(dest ...any) error {
	if f.err != nil {
		return f.err
	}
	for i, d := range dest {
		switch target := d.(type) {
		case *uuid.UUID:
			*target = f.values[i].(uuid.UUID)
		case *string:
			*target = f.values[i].(string)
		case *time.Time:
			*target = f.values[i].(time.Time)
		case **time.Time:
			if f.values[i] == nil {
				*target = nil
			} else {
				*target = f.values[i].(*time.Time)
			}
		default:
			panic("unexpected scan destination")
		}
	}
	return nil
}

func TestScanUser(t *testing.T) {
	id := uuid.New()
	created := time.Date(2026, time.December, 1, 10, 0, 0, 0, time.UTC)
	updated := created.Add(time.Hour)

	deleted := updated.Add(time.Hour)
	avatar := "https://example.com/avatar.png"
	row := &fakeRow{values: []any{id, "Alice", created, updated, avatar, &deleted}}
	user, err := scanUser(row)
	if err != nil {
		t.Fatalf("scanUser() error = %v", err)
	}
	if user.InternalID != id || user.Name != "Alice" || user.AvatarURL != avatar ||
		!user.CreatedAt.Equal(created) || !user.UpdatedAt.Equal(updated) ||
		user.DeletedAt == nil || !user.DeletedAt.Equal(deleted) {
		t.Errorf("scanUser() = %+v", user)
	}

	row = &fakeRow{values: []any{id, "Alice", created, updated, "", nil}}
	user, err = scanUser(row)
	if err != nil {
		t.Fatalf("scanUser() with NULL deleted_at error = %v", err)
	}
	if user.DeletedAt != nil {
		t.Errorf("DeletedAt = %v, want nil", user.DeletedAt)
	}
}

func TestScanUserNoRows(t *testing.T) {
	_, err := scanUser(&fakeRow{err: pgx.ErrNoRows})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestScanUserOtherError(t *testing.T) {
	want := errors.New("connection reset")
	_, err := scanUser(&fakeRow{err: want})
	if !errors.Is(err, want) || errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want the original error", err)
	}
}

func TestUniqueConstraint(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantName   string
		wantResult bool
	}{
		{
			name:       "unique violation",
			err:        &pgconn.PgError{Code: "23505", ConstraintName: "user_pkey"},
			wantName:   "user_pkey",
			wantResult: true,
		},
		{name: "other postgres error", err: &pgconn.PgError{Code: "23503"}},
		{name: "plain error", err: errors.New("boom")},
		{name: "nil", err: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name, ok := uniqueConstraint(tt.err)
			if ok != tt.wantResult || name != tt.wantName {
				t.Errorf("uniqueConstraint() = (%q, %v), want (%q, %v)", name, ok, tt.wantName, tt.wantResult)
			}
		})
	}
}

func TestWrap(t *testing.T) {
	cause := errors.New("cause")
	err := wrap("upsert user", cause)
	if !errors.Is(err, cause) {
		t.Errorf("errors.Is() = false, want true")
	}
	if !strings.Contains(err.Error(), "upsert user") || !strings.Contains(err.Error(), "cause") {
		t.Errorf("error message = %q", err.Error())
	}
}

func TestNewID(t *testing.T) {
	if newID() == uuid.Nil {
		t.Error("newID() returned uuid.Nil")
	}
}
