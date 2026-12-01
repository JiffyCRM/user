package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	userv1 "github.com/JiffyCRM/user/api/user/v1"
	"github.com/JiffyCRM/user/internal/auth"
	"github.com/JiffyCRM/user/internal/identitylink"
	"github.com/JiffyCRM/user/internal/store"
)

var (
	callerID = mustUUID("6ba7b810-9dad-11d1-80b4-00c04fd430c8")
	otherID  = mustUUID("6ba7b811-9dad-11d1-80b4-00c04fd430c9")
)

type fakeStore struct {
	store.Store

	upsertUserFn func(context.Context, store.UpsertUserInput) (store.User, error)
	getUserFn    func(context.Context, uuid.UUID) (store.User, error)
	deleteUserFn func(context.Context, uuid.UUID) error
}

func (f *fakeStore) UpsertUser(ctx context.Context, input store.UpsertUserInput) (store.User, error) {
	if f.upsertUserFn != nil {
		return f.upsertUserFn(ctx, input)
	}
	return store.User{}, errors.New("unexpected UpsertUser call")
}

func (f *fakeStore) GetUser(ctx context.Context, internalID uuid.UUID) (store.User, error) {
	if f.getUserFn != nil {
		return f.getUserFn(ctx, internalID)
	}
	return store.User{}, errors.New("unexpected GetUser call")
}

func (f *fakeStore) DeleteUser(ctx context.Context, internalID uuid.UUID) error {
	if f.deleteUserFn != nil {
		return f.deleteUserFn(ctx, internalID)
	}
	return errors.New("unexpected DeleteUser call")
}

func (f *fakeStore) Ping(context.Context) error { return nil }

type fakeIdentity struct {
	getByUserIDFn func(context.Context, uuid.UUID) error
	calls         []uuid.UUID
}

func (f *fakeIdentity) GetByUserID(ctx context.Context, userID uuid.UUID) error {
	f.calls = append(f.calls, userID)
	if f.getByUserIDFn != nil {
		return f.getByUserIDFn(ctx, userID)
	}
	return nil
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestService(st store.Store, identities IdentityChecker, opts ...Option) *UserService {
	return New(st, identities, testLogger(), opts...)
}

func contextForUser(t *testing.T, userID uuid.UUID) context.Context {
	t.Helper()

	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(auth.MetadataKey, userID.String()))
	interceptor := auth.UnaryServerInterceptor()
	var captured context.Context
	_, err := interceptor(ctx, nil, &grpc.UnaryServerInfo{
		FullMethod: "/user.v1.UserService/UpsertUser",
	}, func(ctx context.Context, _ any) (any, error) {
		captured = ctx
		return nil, nil
	})
	if err != nil {
		t.Fatalf("auth interceptor error = %v", err)
	}
	return captured
}

func mustUUID(raw string) uuid.UUID {
	id, err := uuid.Parse(raw)
	if err != nil {
		panic(fmt.Sprintf("parse uuid %q: %v", raw, err))
	}
	return id
}

func sampleUser(id uuid.UUID, name string) store.User {
	now := time.Date(2026, time.December, 1, 12, 0, 0, 0, time.UTC)
	return store.User{InternalID: id, Name: name, CreatedAt: now, UpdatedAt: now}
}

func assertCode(t *testing.T, err error, want codes.Code) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with code %v, got nil", want)
	}
	if got := status.Code(err); got != want {
		t.Fatalf("code = %v, want %v (error: %v)", got, want, err)
	}
}

// ---------------------------------------------------------------------------
// UpsertUser
// ---------------------------------------------------------------------------

func TestUpsertUser(t *testing.T) {
	var (
		gotInput    store.UpsertUserInput
		storeCalled bool
	)
	st := &fakeStore{
		upsertUserFn: func(_ context.Context, input store.UpsertUserInput) (store.User, error) {
			storeCalled = true
			gotInput = input
			return sampleUser(input.InternalID, input.Name), nil
		},
	}
	identities := &fakeIdentity{}
	svc := newTestService(st, identities)

	user, err := svc.UpsertUser(contextForUser(t, callerID), &userv1.UpsertUserRequest{
		InternalId: callerID.String(),
		Name:       "  Alice  ",
	})
	if err != nil {
		t.Fatalf("UpsertUser() error = %v", err)
	}

	if !storeCalled {
		t.Fatal("store.UpsertUser was not called")
	}
	if gotInput.InternalID != callerID {
		t.Errorf("store input internal_id = %v, want %v", gotInput.InternalID, callerID)
	}
	if gotInput.Name != "Alice" {
		t.Errorf("store input name = %q, want %q", gotInput.Name, "Alice")
	}
	if user.InternalId != callerID.String() || user.Name != "Alice" {
		t.Errorf("response = %+v, want internal_id=%s name=Alice", user, callerID)
	}
	if user.CreatedAt == nil || user.UpdatedAt == nil {
		t.Error("response timestamps are nil")
	}
	if len(identities.calls) != 1 || identities.calls[0] != callerID {
		t.Errorf("identity calls = %v, want [%s]", identities.calls, callerID)
	}
}

func TestUpsertUserWithAvatar(t *testing.T) {
	const avatar = "https://example.com/avatar.png"
	var gotAvatar string
	st := &fakeStore{
		upsertUserFn: func(_ context.Context, input store.UpsertUserInput) (store.User, error) {
			gotAvatar = input.AvatarURL
			user := sampleUser(input.InternalID, input.Name)
			user.AvatarURL = input.AvatarURL
			return user, nil
		},
	}
	svc := newTestService(st, &fakeIdentity{})

	user, err := svc.UpsertUser(contextForUser(t, callerID), &userv1.UpsertUserRequest{
		InternalId: callerID.String(),
		Name:       "Alice",
		AvatarUrl:  "  " + avatar + "  ",
	})
	if err != nil {
		t.Fatalf("UpsertUser() error = %v", err)
	}
	if gotAvatar != avatar {
		t.Errorf("store avatar_url = %q, want %q", gotAvatar, avatar)
	}
	if user.AvatarUrl != avatar {
		t.Errorf("response avatar_url = %q, want %q", user.AvatarUrl, avatar)
	}
}

func TestUpsertUserInvalidAvatar(t *testing.T) {
	tests := []struct {
		name string
		url  string
	}{
		{name: "too long", url: strings.Repeat("a", maxAvatarURLLength+1)},
		{name: "control character", url: "https://example.com/\x00avatar"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			identities := &fakeIdentity{}
			svc := newTestService(&fakeStore{}, identities)
			_, err := svc.UpsertUser(contextForUser(t, callerID), &userv1.UpsertUserRequest{
				InternalId: callerID.String(),
				Name:       "Alice",
				AvatarUrl:  tt.url,
			})
			assertCode(t, err, codes.InvalidArgument)
			if len(identities.calls) != 0 {
				t.Errorf("identity service called for invalid avatar: %v", identities.calls)
			}
		})
	}
}

func TestUpsertUserWrongCaller(t *testing.T) {
	identities := &fakeIdentity{}
	svc := newTestService(&fakeStore{}, identities)

	_, err := svc.UpsertUser(contextForUser(t, callerID), &userv1.UpsertUserRequest{
		InternalId: otherID.String(),
		Name:       "Alice",
	})
	assertCode(t, err, codes.PermissionDenied)

	if len(identities.calls) != 0 {
		t.Errorf("identity service called for a forbidden request: %v", identities.calls)
	}
}

func TestUpsertUserMissingAuth(t *testing.T) {
	identities := &fakeIdentity{}
	svc := newTestService(&fakeStore{}, identities)

	_, err := svc.UpsertUser(context.Background(), &userv1.UpsertUserRequest{
		InternalId: callerID.String(),
		Name:       "Alice",
	})
	assertCode(t, err, codes.Unauthenticated)

	if len(identities.calls) != 0 {
		t.Errorf("identity service called without auth: %v", identities.calls)
	}
}

func TestUpsertUserInvalidRequests(t *testing.T) {
	tests := []struct {
		name string
		req  *userv1.UpsertUserRequest
	}{
		{name: "empty name", req: &userv1.UpsertUserRequest{InternalId: callerID.String(), Name: ""}},
		{name: "name too long", req: &userv1.UpsertUserRequest{InternalId: callerID.String(), Name: strings.Repeat("a", 101)}},
		{name: "name with newline", req: &userv1.UpsertUserRequest{InternalId: callerID.String(), Name: "Alice\nBob"}},
		{name: "invalid internal_id", req: &userv1.UpsertUserRequest{InternalId: "not-a-uuid", Name: "Alice"}},
		{name: "missing internal_id", req: &userv1.UpsertUserRequest{Name: "Alice"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			identities := &fakeIdentity{}
			svc := newTestService(&fakeStore{}, identities)

			_, err := svc.UpsertUser(contextForUser(t, callerID), tt.req)
			assertCode(t, err, codes.InvalidArgument)
			if len(identities.calls) != 0 {
				t.Errorf("identity service called for invalid request: %v", identities.calls)
			}
		})
	}
}

func TestUpsertUserIdentityNotFound(t *testing.T) {
	st := &fakeStore{}
	identities := &fakeIdentity{
		getByUserIDFn: func(context.Context, uuid.UUID) error { return identitylink.ErrNotFound },
	}
	svc := newTestService(st, identities)

	_, err := svc.UpsertUser(contextForUser(t, callerID), &userv1.UpsertUserRequest{
		InternalId: callerID.String(),
		Name:       "Alice",
	})
	assertCode(t, err, codes.NotFound)

	if len(identities.calls) != 1 {
		t.Errorf("identity calls = %v, want exactly one", identities.calls)
	}
}

func TestUpsertUserIdentityUnavailable(t *testing.T) {
	identities := &fakeIdentity{
		getByUserIDFn: func(context.Context, uuid.UUID) error { return errors.New("dial failed") },
	}
	svc := newTestService(&fakeStore{}, identities)

	_, err := svc.UpsertUser(contextForUser(t, callerID), &userv1.UpsertUserRequest{
		InternalId: callerID.String(),
		Name:       "Alice",
	})
	assertCode(t, err, codes.Unavailable)
}

func TestUpsertUserStoreErrors(t *testing.T) {
	tests := []struct {
		name     string
		storeErr error
		wantCode codes.Code
	}{
		{name: "not found", storeErr: store.ErrNotFound, wantCode: codes.NotFound},
		{name: "conflict", storeErr: store.ErrConflict, wantCode: codes.Aborted},
		{name: "unexpected", storeErr: errors.New("connection reset"), wantCode: codes.Internal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := &fakeStore{
				upsertUserFn: func(context.Context, store.UpsertUserInput) (store.User, error) {
					return store.User{}, tt.storeErr
				},
			}
			svc := newTestService(st, &fakeIdentity{})

			_, err := svc.UpsertUser(contextForUser(t, callerID), &userv1.UpsertUserRequest{
				InternalId: callerID.String(),
				Name:       "Alice",
			})
			assertCode(t, err, tt.wantCode)
		})
	}
}

// ---------------------------------------------------------------------------
// GetUser
// ---------------------------------------------------------------------------

func TestGetUser(t *testing.T) {
	st := &fakeStore{
		getUserFn: func(_ context.Context, id uuid.UUID) (store.User, error) {
			if id != callerID {
				t.Errorf("store internal_id = %v, want %v", id, callerID)
			}
			return sampleUser(id, "Alice"), nil
		},
	}
	identities := &fakeIdentity{}
	svc := newTestService(st, identities)

	user, err := svc.GetUser(contextForUser(t, callerID), &userv1.GetUserRequest{
		InternalId: callerID.String(),
	})
	if err != nil {
		t.Fatalf("GetUser() error = %v", err)
	}
	if user.InternalId != callerID.String() || user.Name != "Alice" {
		t.Errorf("response = %+v, want internal_id=%s name=Alice", user, callerID)
	}
	if user.CreatedAt == nil || user.UpdatedAt == nil {
		t.Error("response timestamps are nil")
	}
	if len(identities.calls) != 0 {
		t.Errorf("GetUser must not call identity-link, got %v", identities.calls)
	}
}

func TestGetUserAllowsOtherCaller(t *testing.T) {
	st := &fakeStore{
		getUserFn: func(_ context.Context, id uuid.UUID) (store.User, error) {
			return sampleUser(id, "Bob"), nil
		},
	}
	svc := newTestService(st, &fakeIdentity{})

	user, err := svc.GetUser(contextForUser(t, callerID), &userv1.GetUserRequest{
		InternalId: otherID.String(),
	})
	if err != nil {
		t.Fatalf("GetUser() error = %v", err)
	}
	if user.InternalId != otherID.String() {
		t.Errorf("InternalId = %q, want %q", user.InternalId, otherID)
	}
}

func TestGetUserNotFound(t *testing.T) {
	st := &fakeStore{
		getUserFn: func(context.Context, uuid.UUID) (store.User, error) {
			return store.User{}, store.ErrNotFound
		},
	}
	svc := newTestService(st, &fakeIdentity{})

	_, err := svc.GetUser(contextForUser(t, callerID), &userv1.GetUserRequest{
		InternalId: otherID.String(),
	})
	assertCode(t, err, codes.NotFound)
}

func TestGetUserStoreError(t *testing.T) {
	st := &fakeStore{
		getUserFn: func(context.Context, uuid.UUID) (store.User, error) {
			return store.User{}, errors.New("connection reset")
		},
	}
	svc := newTestService(st, &fakeIdentity{})

	_, err := svc.GetUser(contextForUser(t, callerID), &userv1.GetUserRequest{
		InternalId: otherID.String(),
	})
	assertCode(t, err, codes.Internal)
}

func TestGetUserInvalidRequests(t *testing.T) {
	tests := []struct {
		name string
		req  *userv1.GetUserRequest
		ctx  func(*testing.T) context.Context
		want codes.Code
	}{
		{
			name: "invalid internal_id",
			req:  &userv1.GetUserRequest{InternalId: "not-a-uuid"},
			ctx:  func(t *testing.T) context.Context { return contextForUser(t, callerID) },
			want: codes.InvalidArgument,
		},
		{
			name: "missing internal_id",
			req:  &userv1.GetUserRequest{},
			ctx:  func(t *testing.T) context.Context { return contextForUser(t, callerID) },
			want: codes.InvalidArgument,
		},
		{
			name: "missing auth",
			req:  &userv1.GetUserRequest{InternalId: otherID.String()},
			ctx:  func(*testing.T) context.Context { return context.Background() },
			want: codes.Unauthenticated,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newTestService(&fakeStore{}, &fakeIdentity{})
			_, err := svc.GetUser(tt.ctx(t), tt.req)
			assertCode(t, err, tt.want)
		})
	}
}

// ---------------------------------------------------------------------------
// DeleteUser
// ---------------------------------------------------------------------------

func TestDeleteUser(t *testing.T) {
	var deletedID uuid.UUID
	st := &fakeStore{
		deleteUserFn: func(_ context.Context, id uuid.UUID) error {
			deletedID = id
			return nil
		},
	}
	svc := newTestService(st, &fakeIdentity{})

	_, err := svc.DeleteUser(contextForUser(t, callerID), &userv1.DeleteUserRequest{
		InternalId: callerID.String(),
	})
	if err != nil {
		t.Fatalf("DeleteUser() error = %v", err)
	}
	if deletedID != callerID {
		t.Errorf("deleted internal_id = %v, want %v", deletedID, callerID)
	}
}

func TestDeleteUserRejections(t *testing.T) {
	tests := []struct {
		name string
		req  *userv1.DeleteUserRequest
		ctx  func(*testing.T) context.Context
		want codes.Code
	}{
		{
			name: "wrong caller",
			req:  &userv1.DeleteUserRequest{InternalId: otherID.String()},
			ctx:  func(t *testing.T) context.Context { return contextForUser(t, callerID) },
			want: codes.PermissionDenied,
		},
		{
			name: "invalid id",
			req:  &userv1.DeleteUserRequest{InternalId: "not-a-uuid"},
			ctx:  func(t *testing.T) context.Context { return contextForUser(t, callerID) },
			want: codes.InvalidArgument,
		},
		{
			name: "missing auth",
			req:  &userv1.DeleteUserRequest{InternalId: callerID.String()},
			ctx:  func(*testing.T) context.Context { return context.Background() },
			want: codes.Unauthenticated,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newTestService(&fakeStore{}, &fakeIdentity{})
			_, err := svc.DeleteUser(tt.ctx(t), tt.req)
			assertCode(t, err, tt.want)
		})
	}
}

func TestDeleteUserStoreErrors(t *testing.T) {
	tests := []struct {
		storeErr error
		want     codes.Code
	}{
		{storeErr: store.ErrNotFound, want: codes.NotFound},
		{storeErr: errors.New("connection reset"), want: codes.Internal},
	}

	for _, tt := range tests {
		t.Run(tt.want.String(), func(t *testing.T) {
			st := &fakeStore{
				deleteUserFn: func(context.Context, uuid.UUID) error { return tt.storeErr },
			}
			svc := newTestService(st, &fakeIdentity{})
			_, err := svc.DeleteUser(contextForUser(t, callerID), &userv1.DeleteUserRequest{
				InternalId: callerID.String(),
			})
			assertCode(t, err, tt.want)
		})
	}
}

// ---------------------------------------------------------------------------
// GetUser cache
// ---------------------------------------------------------------------------

func TestGetUserUsesCache(t *testing.T) {
	getCalls := 0
	st := &fakeStore{
		getUserFn: func(_ context.Context, id uuid.UUID) (store.User, error) {
			getCalls++
			user := sampleUser(id, "Alice")
			user.AvatarURL = "https://example.com/avatar.png"
			return user, nil
		},
	}
	svc := newTestService(st, &fakeIdentity{}, WithCache(time.Minute))
	ctx := contextForUser(t, callerID)

	for range 2 {
		user, err := svc.GetUser(ctx, &userv1.GetUserRequest{InternalId: callerID.String()})
		if err != nil {
			t.Fatalf("GetUser() error = %v", err)
		}
		if user.Name != "Alice" || user.AvatarUrl != "https://example.com/avatar.png" {
			t.Errorf("response = %+v", user)
		}
	}
	if getCalls != 1 {
		t.Errorf("store.GetUser calls = %d, want 1", getCalls)
	}
}

func TestUpsertRefreshesCache(t *testing.T) {
	getCalls := 0
	st := &fakeStore{
		getUserFn: func(_ context.Context, id uuid.UUID) (store.User, error) {
			getCalls++
			return sampleUser(id, "Alice"), nil
		},
		upsertUserFn: func(_ context.Context, input store.UpsertUserInput) (store.User, error) {
			user := sampleUser(input.InternalID, "Bob")
			user.AvatarURL = input.AvatarURL
			return user, nil
		},
	}
	svc := newTestService(st, &fakeIdentity{}, WithCache(time.Minute))
	ctx := contextForUser(t, callerID)

	if _, err := svc.GetUser(ctx, &userv1.GetUserRequest{InternalId: callerID.String()}); err != nil {
		t.Fatalf("GetUser() error = %v", err)
	}
	if _, err := svc.UpsertUser(ctx, &userv1.UpsertUserRequest{
		InternalId: callerID.String(),
		Name:       "Bob",
	}); err != nil {
		t.Fatalf("UpsertUser() error = %v", err)
	}
	user, err := svc.GetUser(ctx, &userv1.GetUserRequest{InternalId: callerID.String()})
	if err != nil {
		t.Fatalf("GetUser() error = %v", err)
	}
	if user.Name != "Bob" {
		t.Errorf("cached user name = %q, want Bob", user.Name)
	}
	if getCalls != 1 {
		t.Errorf("store.GetUser calls = %d, want 1", getCalls)
	}
}

func TestDeleteUserInvalidatesCache(t *testing.T) {
	getCalls := 0
	st := &fakeStore{
		getUserFn: func(_ context.Context, id uuid.UUID) (store.User, error) {
			getCalls++
			if getCalls > 1 {
				return store.User{}, store.ErrNotFound
			}
			return sampleUser(id, "Alice"), nil
		},
		deleteUserFn: func(context.Context, uuid.UUID) error { return nil },
	}
	svc := newTestService(st, &fakeIdentity{}, WithCache(time.Minute))
	ctx := contextForUser(t, callerID)
	req := &userv1.GetUserRequest{InternalId: callerID.String()}

	if _, err := svc.GetUser(ctx, req); err != nil {
		t.Fatalf("GetUser() error = %v", err)
	}
	if _, err := svc.DeleteUser(ctx, &userv1.DeleteUserRequest{InternalId: callerID.String()}); err != nil {
		t.Fatalf("DeleteUser() error = %v", err)
	}
	_, err := svc.GetUser(ctx, req)
	assertCode(t, err, codes.NotFound)
	if getCalls != 2 {
		t.Errorf("store.GetUser calls = %d, want 2", getCalls)
	}
}

// ---------------------------------------------------------------------------
// Validation helpers
// ---------------------------------------------------------------------------

func TestParseUUIDField(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantErr bool
	}{
		{name: "valid", raw: callerID.String()},
		{name: "surrounded by whitespace", raw: "  " + callerID.String() + "  "},
		{name: "empty", raw: "", wantErr: true},
		{name: "whitespace only", raw: "   ", wantErr: true},
		{name: "malformed", raw: "not-a-uuid", wantErr: true},
		{name: "nil uuid", raw: uuid.Nil.String(), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseUUIDField("internal_id", tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseUUIDField(%q) succeeded, want error", tt.raw)
				}
				if got != uuid.Nil {
					t.Errorf("got %v, want uuid.Nil on error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseUUIDField(%q) error = %v", tt.raw, err)
			}
			if got != callerID {
				t.Errorf("got %v, want %v", got, callerID)
			}
		})
	}
}

func TestNormalizeRequiredName(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{name: "trimmed", raw: "  Alice  ", want: "Alice"},
		{name: "unicode", raw: "Алиса", want: "Алиса"},
		{name: "max length", raw: strings.Repeat("a", 100), want: strings.Repeat("a", 100)},
		{name: "max length multibyte", raw: strings.Repeat("你", 100), want: strings.Repeat("你", 100)},
		{name: "empty", raw: "   ", wantErr: true},
		{name: "too long", raw: strings.Repeat("a", 101), wantErr: true},
		{name: "too long multibyte", raw: strings.Repeat("你", 101), wantErr: true},
		{name: "newline", raw: "Alice\nBob", wantErr: true},
		{name: "carriage return", raw: "Alice\rBob", wantErr: true},
		{name: "tab", raw: "Alice\tBob", wantErr: true},
		{name: "nul", raw: "Alice\x00Bob", wantErr: true},
		{name: "delete", raw: "Alice\x7fBob", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeRequiredName("name", tt.raw, 100)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("normalizeRequiredName(%q) succeeded, want error", tt.raw)
				}
				return
			}
			if err != nil {
				t.Fatalf("normalizeRequiredName(%q) error = %v", tt.raw, err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
