package server

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"

	userv1 "github.com/JiffyCRM/user/api/user/v1"
	"github.com/JiffyCRM/user/internal/auth"
)

type identityHealthChecker interface {
	Healthy(ctx context.Context) error
}

func NewGRPCServer(userService userv1.UserServiceServer, logger *slog.Logger) (*grpc.Server, *health.Server, *Metrics) {
	healthServer := health.NewServer()
	healthServer.SetServingStatus("", healthpb.HealthCheckResponse_NOT_SERVING)

	metrics := NewMetrics()
	grpcServer := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			recoveryInterceptor(logger),
			loggingInterceptor(logger, metrics),
			auth.UnaryServerInterceptor(),
		),
	)

	userv1.RegisterUserServiceServer(grpcServer, userService)
	healthpb.RegisterHealthServer(grpcServer, healthServer)
	reflection.Register(grpcServer)

	return grpcServer, healthServer, metrics
}

// evaluateHealth checks the dependencies that user RPCs need and sets the
// standard gRPC health status for the empty service name.
func evaluateHealth(
	ctx context.Context,
	ping func(context.Context) error,
	identities identityHealthChecker,
	healthServer *health.Server,
	logger *slog.Logger,
) {
	pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	if err := ping(pingCtx); err != nil {
		healthServer.SetServingStatus("", healthpb.HealthCheckResponse_NOT_SERVING)
		logger.Warn("database health check failed", "error", err)
		return
	}

	if identities != nil {
		identityCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if err := identities.Healthy(identityCtx); err != nil {
			healthServer.SetServingStatus("", healthpb.HealthCheckResponse_NOT_SERVING)
			logger.Warn("identity-link health check failed", "error", err)
			return
		}
	}

	healthServer.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
}

func RunHealthLoop(
	ctx context.Context,
	pool *pgxpool.Pool,
	healthServer *health.Server,
	identities identityHealthChecker,
	metrics *Metrics,
	logger *slog.Logger,
	interval time.Duration,
) {
	check := func() {
		evaluateHealth(ctx, pool.Ping, identities, healthServer, logger)
		if metrics != nil {
			snapshot := metrics.Snapshot()
			if snapshot.Requests > 0 {
				logger.Info("gRPC metrics",
					"requests", snapshot.Requests,
					"failures", snapshot.Failures,
					"uptime_seconds", int(snapshot.Uptime.Seconds()),
					"methods", snapshot.ByMethod,
				)
			}
		}
	}

	check()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			healthServer.Shutdown()
			return
		case <-ticker.C:
			check()
		}
	}
}

func recoveryInterceptor(logger *slog.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Error("panic in gRPC handler", "method", info.FullMethod, "panic", recovered)
				err = status.Error(codes.Internal, "internal error")
			}
		}()
		return handler(ctx, req)
	}
}

func loggingInterceptor(logger *slog.Logger, metrics *Metrics) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()
		requestID := uuid.NewString()
		resp, err := handler(ctx, req)
		duration := time.Since(start)
		code := status.Code(err)

		if metrics != nil {
			metrics.Record(info.FullMethod, code, duration)
		}
		logger.Info("gRPC request",
			"request_id", requestID,
			"method", info.FullMethod,
			"code", code.String(),
			"duration_ms", duration.Milliseconds(),
		)
		return resp, err
	}
}
