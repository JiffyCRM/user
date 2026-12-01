package auth

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

var testUserID = uuid.MustParse("6ba7b810-9dad-11d1-80b4-00c04fd430c8")

func TestUserIDFromContext(t *testing.T) {
	if id, ok := UserIDFromContext(context.Background()); ok || id != uuid.Nil {
		t.Fatalf("empty context: got (%v, %v), want (Nil, false)", id, ok)
	}

	ctx := context.WithValue(context.Background(), userIDKey{}, testUserID)
	if id, ok := UserIDFromContext(ctx); !ok || id != testUserID {
		t.Fatalf("populated context: got (%v, %v), want (%v, true)", id, ok, testUserID)
	}

	ctx = context.WithValue(context.Background(), userIDKey{}, uuid.Nil)
	if id, ok := UserIDFromContext(ctx); ok || id != uuid.Nil {
		t.Fatalf("nil uuid context: got (%v, %v), want (Nil, false)", id, ok)
	}
}

func TestUnaryServerInterceptor(t *testing.T) {
	interceptor := UnaryServerInterceptor()
	userMethod := "/user.v1.UserService/GetUser"
	healthMethod := "/grpc.health.v1.Health/Check"

	tests := []struct {
		name     string
		method   string
		md       metadata.MD
		wantCode codes.Code
		wantUser bool
	}{
		{
			name:     "valid metadata",
			method:   userMethod,
			md:       metadata.Pairs(MetadataKey, testUserID.String()),
			wantUser: true,
		},
		{
			name:     "valid metadata with whitespace",
			method:   userMethod,
			md:       metadata.Pairs(MetadataKey, "  "+testUserID.String()+"  "),
			wantUser: true,
		},
		{
			name:     "missing metadata",
			method:   userMethod,
			wantCode: codes.Unauthenticated,
		},
		{
			name:     "empty value",
			method:   userMethod,
			md:       metadata.Pairs(MetadataKey, ""),
			wantCode: codes.Unauthenticated,
		},
		{
			name:   "duplicate values",
			method: userMethod,
			md: metadata.MD{
				MetadataKey: {testUserID.String(), testUserID.String()},
			},
			wantCode: codes.Unauthenticated,
		},
		{
			name:     "malformed uuid",
			method:   userMethod,
			md:       metadata.Pairs(MetadataKey, "not-a-uuid"),
			wantCode: codes.Unauthenticated,
		},
		{
			name:     "nil uuid",
			method:   userMethod,
			md:       metadata.Pairs(MetadataKey, uuid.Nil.String()),
			wantCode: codes.Unauthenticated,
		},
		{
			name:     "health bypasses auth",
			method:   healthMethod,
			wantUser: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			if tt.md != nil {
				ctx = metadata.NewIncomingContext(ctx, tt.md)
			}

			var gotUserID uuid.UUID
			var hasUserID bool
			_, err := interceptor(ctx, nil, &grpc.UnaryServerInfo{FullMethod: tt.method},
				func(handlerCtx context.Context, _ any) (any, error) {
					gotUserID, hasUserID = UserIDFromContext(handlerCtx)
					return nil, nil
				})

			if tt.wantCode != codes.OK {
				if status.Code(err) != tt.wantCode {
					t.Fatalf("code = %v, want %v (error: %v)", status.Code(err), tt.wantCode, err)
				}
				if hasUserID {
					t.Error("handler was called with a user ID on a rejected request")
				}
				return
			}

			if err != nil {
				t.Fatalf("interceptor error = %v", err)
			}
			if hasUserID != tt.wantUser {
				t.Fatalf("handler has user ID = %v, want %v", hasUserID, tt.wantUser)
			}
			if tt.wantUser && gotUserID != testUserID {
				t.Errorf("user ID = %v, want %v", gotUserID, testUserID)
			}
		})
	}
}
