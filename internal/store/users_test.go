package store_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/JiffyCRM/user/internal/store"
)

func mustUUID(t *testing.T, s string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(s)
	if err != nil {
		t.Fatalf("parse uuid %q: %v", s, err)
	}
	return id
}

func TestUpsertUserAndGetUser(t *testing.T) {
	pool := setupTestDB(t)
	defer pool.Close()
	ctx := context.Background()

	st := store.NewPostgres(pool)
	internalID := mustUUID(t, "6ba7b810-9dad-11d1-80b4-00c04fd430c8")

	user, err := st.UpsertUser(ctx, store.UpsertUserInput{
		InternalID: internalID,
		Name:       "Alice",
	})
	require.NoError(t, err)
	require.Equal(t, internalID, user.InternalID)
	require.Equal(t, "Alice", user.Name)
	require.WithinDuration(t, time.Now(), user.CreatedAt, 5*time.Second)
	require.WithinDuration(t, time.Now(), user.UpdatedAt, 5*time.Second)

	got, err := st.GetUser(ctx, internalID)
	require.NoError(t, err)
	require.Equal(t, internalID, got.InternalID)
	require.Equal(t, "Alice", got.Name)
}

func TestUpsertUserUpdatesExisting(t *testing.T) {
	pool := setupTestDB(t)
	defer pool.Close()
	ctx := context.Background()

	st := store.NewPostgres(pool)
	internalID := mustUUID(t, "6ba7b810-9dad-11d1-80b4-00c04fd430c8")

	_, err := st.UpsertUser(ctx, store.UpsertUserInput{
		InternalID: internalID,
		Name:       "Alice",
	})
	require.NoError(t, err)

	user, err := st.UpsertUser(ctx, store.UpsertUserInput{
		InternalID: internalID,
		Name:       "Bob",
	})
	require.NoError(t, err)
	require.Equal(t, "Bob", user.Name)
	require.Equal(t, internalID, user.InternalID)
	require.WithinDuration(t, time.Now(), user.UpdatedAt, 5*time.Second)
}

func TestGetUserNotFound(t *testing.T) {
	pool := setupTestDB(t)
	defer pool.Close()
	ctx := context.Background()

	st := store.NewPostgres(pool)
	_, err := st.GetUser(ctx, uuid.New())
	require.ErrorIs(t, err, store.ErrNotFound)
}

func TestUpsertUserEmptyNameFails(t *testing.T) {
	pool := setupTestDB(t)
	defer pool.Close()
	ctx := context.Background()

	st := store.NewPostgres(pool)
	internalID := uuid.New()

	_, err := st.UpsertUser(ctx, store.UpsertUserInput{
		InternalID: internalID,
		Name:       "",
	})
	require.Error(t, err)
}

func TestUpsertUserNameTooLongFails(t *testing.T) {
	pool := setupTestDB(t)
	defer pool.Close()
	ctx := context.Background()

	st := store.NewPostgres(pool)
	internalID := uuid.New()
	longName := strings.Repeat("a", 101) // longer than 100 character limit

	_, err := st.UpsertUser(ctx, store.UpsertUserInput{
		InternalID: internalID,
		Name:       longName,
	})
	require.Error(t, err)
}

func TestConcurrentUpsertSameUser(t *testing.T) {
	pool := setupTestDB(t)
	defer pool.Close()
	ctx := context.Background()

	st := store.NewPostgres(pool)
	internalID := uuid.New()

	done := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func(name string) {
			_, err := st.UpsertUser(ctx, store.UpsertUserInput{
				InternalID: internalID,
				Name:       name,
			})
			done <- err
		}(string(rune('A' + i)))
	}

	var results []error
	for i := 0; i < 2; i++ {
		results = append(results, <-done)
	}

	// Both should succeed (last writer wins), no data race
	for _, err := range results {
		require.NoError(t, err)
	}

	final, err := st.GetUser(ctx, internalID)
	require.NoError(t, err)
	require.NotEmpty(t, final.Name)
}

func TestMultipleUsersIndependent(t *testing.T) {
	pool := setupTestDB(t)
	defer pool.Close()
	ctx := context.Background()

	st := store.NewPostgres(pool)

	user1ID := uuid.New()
	user2ID := uuid.New()

	_, err := st.UpsertUser(ctx, store.UpsertUserInput{
		InternalID: user1ID,
		Name:       "User One",
	})
	require.NoError(t, err)

	_, err = st.UpsertUser(ctx, store.UpsertUserInput{
		InternalID: user2ID,
		Name:       "User Two",
	})
	require.NoError(t, err)

	u1, err := st.GetUser(ctx, user1ID)
	require.NoError(t, err)
	require.Equal(t, "User One", u1.Name)

	u2, err := st.GetUser(ctx, user2ID)
	require.NoError(t, err)
	require.Equal(t, "User Two", u2.Name)
}

func TestDeleteUserSoftDeletes(t *testing.T) {
	pool := setupTestDB(t)
	defer pool.Close()
	ctx := context.Background()

	st := store.NewPostgres(pool)
	internalID := uuid.New()

	_, err := st.UpsertUser(ctx, store.UpsertUserInput{
		InternalID: internalID,
		Name:       "Alice",
	})
	require.NoError(t, err)

	require.NoError(t, st.DeleteUser(ctx, internalID))

	_, err = st.GetUser(ctx, internalID)
	require.ErrorIs(t, err, store.ErrNotFound)

	var deletedAt *time.Time
	err = pool.QueryRow(ctx, `SELECT deleted_at FROM "user" WHERE internal_id = $1`, internalID).Scan(&deletedAt)
	require.NoError(t, err)
	require.NotNil(t, deletedAt)
}

func TestDeleteUserNotFound(t *testing.T) {
	pool := setupTestDB(t)
	defer pool.Close()

	st := store.NewPostgres(pool)
	require.ErrorIs(t, st.DeleteUser(context.Background(), uuid.New()), store.ErrNotFound)
}

func TestUpsertAfterDeleteRestoresProfile(t *testing.T) {
	pool := setupTestDB(t)
	defer pool.Close()
	ctx := context.Background()

	st := store.NewPostgres(pool)
	internalID := uuid.New()

	_, err := st.UpsertUser(ctx, store.UpsertUserInput{
		InternalID: internalID,
		Name:       "Alice",
	})
	require.NoError(t, err)
	require.NoError(t, st.DeleteUser(ctx, internalID))

	restored, err := st.UpsertUser(ctx, store.UpsertUserInput{
		InternalID: internalID,
		Name:       "Alice Restored",
	})
	require.NoError(t, err)
	require.Nil(t, restored.DeletedAt)

	got, err := st.GetUser(ctx, internalID)
	require.NoError(t, err)
	require.Equal(t, "Alice Restored", got.Name)
}

func TestUpsertUserAvatarURLTooLongFails(t *testing.T) {
	pool := setupTestDB(t)
	defer pool.Close()

	st := store.NewPostgres(pool)
	_, err := st.UpsertUser(context.Background(), store.UpsertUserInput{
		InternalID: uuid.New(),
		Name:       "Alice",
		AvatarURL:  "https://example.com/" + strings.Repeat("a", 2048),
	})
	require.Error(t, err)
}

func TestUpsertUserPreservesCreatedAtOnUpdate(t *testing.T) {
	pool := setupTestDB(t)
	defer pool.Close()
	ctx := context.Background()

	st := store.NewPostgres(pool)
	internalID := uuid.New()

	first, err := st.UpsertUser(ctx, store.UpsertUserInput{
		InternalID: internalID,
		Name:       "First",
	})
	require.NoError(t, err)
	createdAt := first.CreatedAt

	// Small delay to ensure updated_at changes
	time.Sleep(10 * time.Millisecond)

	second, err := st.UpsertUser(ctx, store.UpsertUserInput{
		InternalID: internalID,
		Name:       "Second",
	})
	require.NoError(t, err)

	require.Equal(t, createdAt, second.CreatedAt)
	require.True(t, second.UpdatedAt.After(first.UpdatedAt))
}

var _ = time.Time{}
