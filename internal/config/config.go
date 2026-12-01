package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultGRPCPort = 50053
	defaultCacheTTL = 30 * time.Second
)

type Config struct {
	DatabaseURL      string
	GRPCPort         int
	LogLevel         slog.Level
	IdentityLinkAddr string
	CacheTTL         time.Duration
}

func Load() (Config, error) {
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	port := defaultGRPCPort
	if rawPort := strings.TrimSpace(os.Getenv("GRPC_PORT")); rawPort != "" {
		parsed, err := strconv.Atoi(rawPort)
		if err != nil || parsed < 1 || parsed > 65535 {
			return Config{}, fmt.Errorf("GRPC_PORT must be a valid TCP port")
		}
		port = parsed
	}

	level, err := parseLogLevel(os.Getenv("LOG_LEVEL"))
	if err != nil {
		return Config{}, err
	}

	identityLinkAddr := strings.TrimSpace(os.Getenv("IDENTITY_LINK_ADDR"))
	if identityLinkAddr == "" {
		return Config{}, fmt.Errorf("IDENTITY_LINK_ADDR is required")
	}

	cacheTTL := defaultCacheTTL
	if rawTTL := strings.TrimSpace(os.Getenv("USER_CACHE_TTL")); rawTTL != "" {
		parsed, err := time.ParseDuration(rawTTL)
		if err != nil || parsed < 0 {
			return Config{}, fmt.Errorf("USER_CACHE_TTL must be a non-negative duration")
		}
		cacheTTL = parsed
	}

	return Config{
		DatabaseURL:      databaseURL,
		GRPCPort:         port,
		LogLevel:         level,
		IdentityLinkAddr: identityLinkAddr,
		CacheTTL:         cacheTTL,
	}, nil
}

func (c Config) String() string {
	return fmt.Sprintf(
		"Config{DatabaseURL:<redacted>, GRPCPort:%d, LogLevel:%s, IdentityLinkAddr:%s, CacheTTL:%s}",
		c.GRPCPort,
		c.LogLevel,
		c.IdentityLinkAddr,
		c.CacheTTL,
	)
}

func parseLogLevel(raw string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "info":
		return slog.LevelInfo, nil
	case "debug":
		return slog.LevelDebug, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return slog.LevelInfo, fmt.Errorf("LOG_LEVEL must be one of debug, info, warn, error")
	}
}
