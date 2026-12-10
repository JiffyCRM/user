package identitylink

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	identityv1 "github.com/JiffyCRM/user/api/identity/v1"
	"github.com/JiffyCRM/user/internal/auth"
)

const requestTimeout = 5 * time.Second

var ErrNotFound = errors.New("identity not found")

type Client struct {
	conn   *grpc.ClientConn
	client identityv1.IdentityServiceClient
}

func New(addr string) (*Client, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("create identity-link client: %w", err)
	}
	return &Client{
		conn:   conn,
		client: identityv1.NewIdentityServiceClient(conn),
	}, nil
}

func (c *Client) Close() error {
	return c.conn.Close()
}

// GetByUserID verifies that an internal_id exists in identity-link.
// identity-link requires x-user-id metadata on this RPC, so the caller's
// identity is forwarded as outgoing metadata (incoming metadata is not
// sent on outgoing calls automatically).
func (c *Client) GetByUserID(ctx context.Context, userID uuid.UUID) error {
	callCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	callCtx = metadata.NewOutgoingContext(callCtx, metadata.Pairs(auth.MetadataKey, userID.String()))

	_, err := c.client.GetByUserID(callCtx, &identityv1.GetByUserIDRequest{UserId: userID.String()})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return ErrNotFound
		}
		return fmt.Errorf("identity-link GetByUserID: %w", err)
	}
	return nil
}

// Healthy reports whether identity-link is reachable. Invalid/nil IDs are
// expected to produce an application-level error; only transport failures
// (Unavailable/DeadlineExceeded) mean the dependency is unhealthy.
func (c *Client) Healthy(ctx context.Context) error {
	callCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	_, err := c.client.GetByUserID(callCtx, &identityv1.GetByUserIDRequest{UserId: uuid.Nil.String()})
	if err == nil {
		return nil
	}
	switch status.Code(err) {
	case codes.Unavailable, codes.DeadlineExceeded:
		return fmt.Errorf("identity-link health check: %w", err)
	default:
		return nil
	}
}
