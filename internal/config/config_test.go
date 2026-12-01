package config

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

func setRequiredEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://user:user@localhost:5435/user?sslmode=disable")
	t.Setenv("IDENTITY_LINK_ADDR", "localhost:50051")
}

func TestLoadDefaults(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("GRPC_PORT", "")
	t.Setenv("LOG_LEVEL", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.GRPCPort != defaultGRPCPort {
		t.Errorf("GRPCPort = %d, want %d", cfg.GRPCPort, defaultGRPCPort)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("LogLevel = %v, want info", cfg.LogLevel)
	}
	if cfg.IdentityLinkAddr != "localhost:50051" {
		t.Errorf("IdentityLinkAddr = %q, want localhost:50051", cfg.IdentityLinkAddr)
	}
	if cfg.CacheTTL != defaultCacheTTL {
		t.Errorf("CacheTTL = %v, want %v", cfg.CacheTTL, defaultCacheTTL)
	}
	if strings.Contains(cfg.String(), "postgres://") {
		t.Errorf("String() leaked DatabaseURL: %q", cfg.String())
	}
}

func TestLoadRequiredFields(t *testing.T) {
	tests := []struct {
		name        string
		databaseURL string
		identity    string
	}{
		{name: "missing database url", databaseURL: "", identity: "localhost:50051"},
		{name: "missing identity link addr", databaseURL: "postgres://localhost/user", identity: ""},
		{name: "whitespace only", databaseURL: "   ", identity: "   "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", tt.databaseURL)
			t.Setenv("IDENTITY_LINK_ADDR", tt.identity)
			if _, err := Load(); err == nil {
				t.Fatal("Load() succeeded with a missing required field")
			}
		})
	}
}

func TestLoadGRPCPort(t *testing.T) {
	setRequiredEnv(t)

	tests := []struct {
		raw  string
		want int
		ok   bool
	}{
		{raw: "50053", want: 50053, ok: true},
		{raw: " 50054 ", want: 50054, ok: true},
		{raw: "", want: defaultGRPCPort, ok: true},
		{raw: "abc"},
		{raw: "0"},
		{raw: "65536"},
		{raw: "-1"},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			t.Setenv("GRPC_PORT", tt.raw)
			cfg, err := Load()
			if !tt.ok {
				if err == nil {
					t.Fatalf("Load() succeeded with GRPC_PORT=%q", tt.raw)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if cfg.GRPCPort != tt.want {
				t.Errorf("GRPCPort = %d, want %d", cfg.GRPCPort, tt.want)
			}
		})
	}
}

func TestLoadCacheTTL(t *testing.T) {
	setRequiredEnv(t)

	tests := []struct {
		raw  string
		want time.Duration
		ok   bool
	}{
		{raw: "", want: defaultCacheTTL, ok: true},
		{raw: "0", want: 0, ok: true},
		{raw: "1m30s", want: 90 * time.Second, ok: true},
		{raw: "nonsense"},
		{raw: "-5s"},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			t.Setenv("USER_CACHE_TTL", tt.raw)
			cfg, err := Load()
			if !tt.ok {
				if err == nil {
					t.Fatalf("Load() succeeded with USER_CACHE_TTL=%q", tt.raw)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if cfg.CacheTTL != tt.want {
				t.Errorf("CacheTTL = %v, want %v", cfg.CacheTTL, tt.want)
			}
		})
	}
}

func TestLoadLogLevel(t *testing.T) {
	setRequiredEnv(t)

	tests := []struct {
		raw  string
		want slog.Level
		ok   bool
	}{
		{raw: "", want: slog.LevelInfo, ok: true},
		{raw: "info", want: slog.LevelInfo, ok: true},
		{raw: "DEBUG", want: slog.LevelDebug, ok: true},
		{raw: "warn", want: slog.LevelWarn, ok: true},
		{raw: "warning", want: slog.LevelWarn, ok: true},
		{raw: "error", want: slog.LevelError, ok: true},
		{raw: "verbose"},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			t.Setenv("LOG_LEVEL", tt.raw)
			cfg, err := Load()
			if !tt.ok {
				if err == nil {
					t.Fatalf("Load() succeeded with LOG_LEVEL=%q", tt.raw)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if cfg.LogLevel != tt.want {
				t.Errorf("LogLevel = %v, want %v", cfg.LogLevel, tt.want)
			}
		})
	}
}
