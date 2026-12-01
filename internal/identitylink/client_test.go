package identitylink

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	identityv1 "github.com/JiffyCRM/user/api/identity/v1"
)

type fakeIdentityServer struct {
	identityv1.UnimplementedIdentityServiceServer

	getByUserIDFn func(context.Context, *identityv1.GetByUserIDRequest) (*identityv1.User, error)
}

func (f *fakeIdentityServer) GetByUserID(ctx context.Context, req *identityv1.GetByUserIDRequest) (*identityv1.User, error) {
	if f.getByUserIDFn != nil {
		return f.getByUserIDFn(ctx, req)
	}
	return &identityv1.User{Id: req.GetUserId()}, nil
}

func newTestClient(t *testing.T, srv identityv1.IdentityServiceServer) *Client {
	t.Helper()

	listener := bufconn.Listen(1024 * 1024)
	grpcServer := grpc.NewServer()
	identityv1.RegisterIdentityServiceServer(grpcServer, srv)
	go func() { _ = grpcServer.Serve(listener) }()

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("create test client: %v", err)
	}

	client := &Client{conn: conn, client: identityv1.NewIdentityServiceClient(conn)}
	t.Cleanup(func() {
		_ = conn.Close()
		grpcServer.Stop()
		_ = listener.Close()
	})
	return client
}

func TestGetByUserIDFound(t *testing.T) {
	userID := uuid.New()
	var gotID string
	srv := &fakeIdentityServer{
		getByUserIDFn: func(_ context.Context, req *identityv1.GetByUserIDRequest) (*identityv1.User, error) {
			gotID = req.GetUserId()
			return &identityv1.User{Id: req.GetUserId()}, nil
		},
	}
	client := newTestClient(t, srv)

	if err := client.GetByUserID(context.Background(), userID); err != nil {
		t.Fatalf("GetByUserID() error = %v", err)
	}
	if gotID != userID.String() {
		t.Errorf("request user_id = %q, want %q", gotID, userID)
	}
}

func TestGetByUserIDNotFound(t *testing.T) {
	srv := &fakeIdentityServer{
		getByUserIDFn: func(context.Context, *identityv1.GetByUserIDRequest) (*identityv1.User, error) {
			return nil, status.Error(codes.NotFound, "not found")
		},
	}
	client := newTestClient(t, srv)

	err := client.GetByUserID(context.Background(), uuid.New())
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestGetByUserIDOtherError(t *testing.T) {
	srv := &fakeIdentityServer{
		getByUserIDFn: func(context.Context, *identityv1.GetByUserIDRequest) (*identityv1.User, error) {
			return nil, status.Error(codes.Internal, "boom")
		},
	}
	client := newTestClient(t, srv)

	err := client.GetByUserID(context.Background(), uuid.New())
	if err == nil {
		t.Fatal("GetByUserID() succeeded, want error")
	}
	if errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v, must not be ErrNotFound", err)
	}
}

func TestHealthy(t *testing.T) {
	t.Run("application error means reachable", func(t *testing.T) {
		srv := &fakeIdentityServer{
			getByUserIDFn: func(context.Context, *identityv1.GetByUserIDRequest) (*identityv1.User, error) {
				return nil, status.Error(codes.NotFound, "not found")
			},
		}
		if err := newTestClient(t, srv).Healthy(context.Background()); err != nil {
			t.Fatalf("Healthy() error = %v", err)
		}
	})

	t.Run("unavailable means unhealthy", func(t *testing.T) {
		srv := &fakeIdentityServer{
			getByUserIDFn: func(context.Context, *identityv1.GetByUserIDRequest) (*identityv1.User, error) {
				return nil, status.Error(codes.Unavailable, "down")
			},
		}
		if err := newTestClient(t, srv).Healthy(context.Background()); err == nil {
			t.Fatal("Healthy() succeeded while identity-link is unavailable")
		}
	})
}

func TestGetByUserIDCanceledContext(t *testing.T) {
	srv := &fakeIdentityServer{
		getByUserIDFn: func(ctx context.Context, _ *identityv1.GetByUserIDRequest) (*identityv1.User, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		},
	}
	client := newTestClient(t, srv)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := client.GetByUserID(ctx, uuid.New()); err == nil {
		t.Fatal("GetByUserID() succeeded with a canceled context")
	}
}
