package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"

	userv1 "github.com/JiffyCRM/user/api/user/v1"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestRecoveryInterceptor(t *testing.T) {
	info := &grpc.UnaryServerInfo{FullMethod: "/user.v1.UserService/GetUser"}

	_, err := recoveryInterceptor(testLogger())(context.Background(), nil, info,
		func(context.Context, any) (any, error) { panic("boom") })

	if status.Code(err) != codes.Internal {
		t.Fatalf("code = %v, want %v (error: %v)", status.Code(err), codes.Internal, err)
	}
}

func TestRecoveryInterceptorPassesThroughResult(t *testing.T) {
	info := &grpc.UnaryServerInfo{FullMethod: "/user.v1.UserService/GetUser"}
	wantErr := errors.New("handler error")

	resp, err := recoveryInterceptor(testLogger())(context.Background(), nil, info,
		func(context.Context, any) (any, error) { return "ok", wantErr })

	if resp != "ok" {
		t.Errorf("response = %v, want ok", resp)
	}
	if !errors.Is(err, wantErr) {
		t.Errorf("error = %v, want %v", err, wantErr)
	}
}

func TestLoggingInterceptorPassesThroughResult(t *testing.T) {
	info := &grpc.UnaryServerInfo{FullMethod: "/user.v1.UserService/GetUser"}
	wantErr := errors.New("handler error")

	resp, err := loggingInterceptor(testLogger(), NewMetrics())(context.Background(), nil, info,
		func(context.Context, any) (any, error) { return "ok", wantErr })

	if resp != "ok" {
		t.Errorf("response = %v, want ok", resp)
	}
	if !errors.Is(err, wantErr) {
		t.Errorf("error = %v, want %v", err, wantErr)
	}
}

func TestNewGRPCServerRegistersServices(t *testing.T) {
	grpcServer, healthServer, metrics := NewGRPCServer(&userv1.UnimplementedUserServiceServer{}, testLogger())
	if grpcServer == nil || healthServer == nil || metrics == nil {
		t.Fatal("NewGRPCServer returned nil server, health server, or metrics")
	}
	defer grpcServer.Stop()

	services := grpcServer.GetServiceInfo()
	for _, name := range []string{
		"user.v1.UserService",
		"grpc.health.v1.Health",
		"grpc.reflection.v1.ServerReflection",
	} {
		if _, ok := services[name]; !ok {
			t.Errorf("service %q is not registered; got %v", name, services)
		}
	}
}

type fakeIdentityHealth struct {
	err   error
	calls int
}

func (f *fakeIdentityHealth) Healthy(context.Context) error {
	f.calls++
	return f.err
}

func servingStatus(t *testing.T, healthServer *health.Server) healthpb.HealthCheckResponse_ServingStatus {
	t.Helper()
	resp, err := healthServer.Check(context.Background(), &healthpb.HealthCheckRequest{})
	if err != nil {
		t.Fatalf("health check error = %v", err)
	}
	return resp.GetStatus()
}

func TestEvaluateHealth(t *testing.T) {
	tests := []struct {
		name        string
		pingErr     error
		identityErr error
		want        healthpb.HealthCheckResponse_ServingStatus
		wantCalls   int
	}{
		{name: "all healthy", want: healthpb.HealthCheckResponse_SERVING, wantCalls: 1},
		{name: "database down", pingErr: errors.New("db down"), want: healthpb.HealthCheckResponse_NOT_SERVING, wantCalls: 0},
		{name: "identity down", identityErr: errors.New("identity down"), want: healthpb.HealthCheckResponse_NOT_SERVING, wantCalls: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			healthServer := health.NewServer()
			identities := &fakeIdentityHealth{err: tt.identityErr}
			ping := func(context.Context) error { return tt.pingErr }

			evaluateHealth(context.Background(), ping, identities, healthServer, testLogger())

			if got := servingStatus(t, healthServer); got != tt.want {
				t.Errorf("status = %v, want %v", got, tt.want)
			}
			if identities.calls != tt.wantCalls {
				t.Errorf("identity health calls = %d, want %d", identities.calls, tt.wantCalls)
			}
		})
	}
}

func TestEvaluateHealthWithoutIdentityChecker(t *testing.T) {
	healthServer := health.NewServer()
	evaluateHealth(context.Background(), func(context.Context) error { return nil }, nil, healthServer, testLogger())
	if got := servingStatus(t, healthServer); got != healthpb.HealthCheckResponse_SERVING {
		t.Errorf("status = %v, want SERVING", got)
	}
}
