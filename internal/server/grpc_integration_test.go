package server

import (
	"context"
	"io"
	"log/slog"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	userv1 "github.com/JiffyCRM/user/api/user/v1"
	"github.com/JiffyCRM/user/internal/auth"
	"github.com/JiffyCRM/user/internal/service"
	"github.com/JiffyCRM/user/internal/store"
)

type smokeStore struct {
	mu    sync.Mutex
	users map[uuid.UUID]store.User
}

func (s *smokeStore) Ping(context.Context) error { return nil }

func (s *smokeStore) UpsertUser(_ context.Context, input store.UpsertUserInput) (store.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	createdAt := now
	if existing, ok := s.users[input.InternalID]; ok {
		createdAt = existing.CreatedAt
	}
	user := store.User{
		InternalID: input.InternalID,
		Name:       input.Name,
		AvatarURL:  input.AvatarURL,
		CreatedAt:  createdAt,
		UpdatedAt:  now,
	}
	s.users[input.InternalID] = user
	return user, nil
}

func (s *smokeStore) GetUser(_ context.Context, internalID uuid.UUID) (store.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	user, ok := s.users[internalID]
	if !ok {
		return store.User{}, store.ErrNotFound
	}
	return user, nil
}

func (s *smokeStore) DeleteUser(_ context.Context, internalID uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.users[internalID]; !ok {
		return store.ErrNotFound
	}
	delete(s.users, internalID)
	return nil
}

type smokeIdentity struct{}

func (*smokeIdentity) GetByUserID(context.Context, uuid.UUID) error { return nil }

func TestGRPCUpsertGetDeleteSmoke(t *testing.T) {
	userID := uuid.New()
	const avatarURL = "https://example.com/avatar.png"

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	userService := service.New(&smokeStore{users: make(map[uuid.UUID]store.User)}, &smokeIdentity{}, logger)
	grpcServer, _, _ := NewGRPCServer(userService, logger)
	defer grpcServer.Stop()

	listener := bufconn.Listen(1024 * 1024)
	go func() { _ = grpcServer.Serve(listener) }()
	defer listener.Close()

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("create client: %v", err)
	}
	defer conn.Close()

	client := userv1.NewUserServiceClient(conn)
	ctx := metadata.NewOutgoingContext(context.Background(), metadata.Pairs(auth.MetadataKey, userID.String()))

	upserted, err := client.UpsertUser(ctx, &userv1.UpsertUserRequest{
		InternalId: userID.String(),
		Name:       "Alice",
		AvatarUrl:  avatarURL,
	})
	if err != nil {
		t.Fatalf("UpsertUser() error = %v", err)
	}
	if upserted.GetInternalId() != userID.String() || upserted.GetName() != "Alice" || upserted.GetAvatarUrl() != avatarURL {
		t.Fatalf("UpsertUser() = %+v", upserted)
	}

	got, err := client.GetUser(ctx, &userv1.GetUserRequest{InternalId: userID.String()})
	if err != nil {
		t.Fatalf("GetUser() error = %v", err)
	}
	if got.GetName() != "Alice" || got.GetAvatarUrl() != avatarURL {
		t.Fatalf("GetUser() = %+v", got)
	}

	if _, err := client.DeleteUser(ctx, &userv1.DeleteUserRequest{InternalId: userID.String()}); err != nil {
		t.Fatalf("DeleteUser() error = %v", err)
	}
	if _, err := client.GetUser(ctx, &userv1.GetUserRequest{InternalId: userID.String()}); status.Code(err) != codes.NotFound {
		t.Fatalf("GetUser() after delete code = %v, want %v (error: %v)", status.Code(err), codes.NotFound, err)
	}

	if _, err := client.GetUser(context.Background(), &userv1.GetUserRequest{InternalId: userID.String()}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("GetUser() without metadata code = %v, want %v (error: %v)", status.Code(err), codes.Unauthenticated, err)
	}
}
