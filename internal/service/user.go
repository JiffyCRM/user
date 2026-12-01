package service

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	userv1 "github.com/JiffyCRM/user/api/user/v1"
	"github.com/JiffyCRM/user/internal/auth"
	"github.com/JiffyCRM/user/internal/identitylink"
	"github.com/JiffyCRM/user/internal/store"
)

const maxAvatarURLLength = 2048

// IdentityChecker verifies that an internal_id exists in identity-link.
// Keeping this as an interface lets unit tests fake the downstream service.
type IdentityChecker interface {
	GetByUserID(ctx context.Context, userID uuid.UUID) error
}

type userCache interface {
	Get(uuid.UUID) (store.User, bool)
	Put(uuid.UUID, store.User)
	Delete(uuid.UUID)
}

type UserService struct {
	userv1.UnimplementedUserServiceServer

	store      store.Store
	identities IdentityChecker
	cache      userCache
	logger     *slog.Logger
}

type Option func(*UserService)

// WithCache enables a TTL cache for GetUser. A non-positive TTL disables it.
func WithCache(ttl time.Duration) Option {
	return func(s *UserService) {
		if ttl > 0 {
			s.cache = NewUserCache(ttl)
		}
	}
}

func New(st store.Store, identities IdentityChecker, logger *slog.Logger, opts ...Option) *UserService {
	svc := &UserService{store: st, identities: identities, logger: logger}
	for _, opt := range opts {
		opt(svc)
	}
	return svc
}

func currentUserID(ctx context.Context) (uuid.UUID, error) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		return uuid.Nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}
	return userID, nil
}

func (s *UserService) UpsertUser(ctx context.Context, req *userv1.UpsertUserRequest) (*userv1.User, error) {
	callerID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	internalID, err := parseUUIDField("internal_id", req.GetInternalId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if internalID != callerID {
		return nil, status.Error(codes.PermissionDenied, "you can only manage your own profile")
	}
	name, err := normalizeRequiredName("name", req.GetName(), 100)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	avatarURL, err := normalizeOptionalString("avatar_url", req.GetAvatarUrl(), maxAvatarURLLength)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	// Verify the user exists in identity-link before creating/updating profile
	if err := s.identities.GetByUserID(ctx, internalID); err != nil {
		if errors.Is(err, identitylink.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "user not found in identity service")
		}
		return nil, status.Error(codes.Unavailable, "identity service unavailable")
	}

	user, err := s.store.UpsertUser(ctx, store.UpsertUserInput{
		InternalID: internalID,
		Name:       name,
		AvatarURL:  avatarURL,
	})
	if err != nil {
		return nil, s.mapStoreError("UpsertUser", err)
	}
	if s.cache != nil {
		s.cache.Put(internalID, user)
	}
	return userToProto(user), nil
}

func (s *UserService) GetUser(ctx context.Context, req *userv1.GetUserRequest) (*userv1.User, error) {
	if _, err := currentUserID(ctx); err != nil {
		return nil, err
	}
	internalID, err := parseUUIDField("internal_id", req.GetInternalId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	if s.cache != nil {
		if user, ok := s.cache.Get(internalID); ok {
			return userToProto(user), nil
		}
	}

	user, err := s.store.GetUser(ctx, internalID)
	if err != nil {
		return nil, s.mapStoreError("GetUser", err)
	}
	if s.cache != nil {
		s.cache.Put(internalID, user)
	}
	return userToProto(user), nil
}

func (s *UserService) DeleteUser(ctx context.Context, req *userv1.DeleteUserRequest) (*emptypb.Empty, error) {
	callerID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	internalID, err := parseUUIDField("internal_id", req.GetInternalId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if internalID != callerID {
		return nil, status.Error(codes.PermissionDenied, "you can only delete your own profile")
	}

	if err := s.store.DeleteUser(ctx, internalID); err != nil {
		return nil, s.mapStoreError("DeleteUser", err)
	}
	if s.cache != nil {
		s.cache.Delete(internalID)
	}
	return &emptypb.Empty{}, nil
}
