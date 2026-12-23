package config_test

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/seplatform/backend/internal/config"
)

var configKeys = []string{
	"APP_ENV",
	"APP_NAME",
	"APP_VERSION",
	"HTTP_HOST",
	"HTTP_PORT",
	"HTTP_READ_TIMEOUT",
	"HTTP_WRITE_TIMEOUT",
	"HTTP_IDLE_TIMEOUT",
	"HTTP_BODY_LIMIT",
	"LOG_LEVEL",
	"LOG_FORMAT",
	"DB_MAX_CONNS",
	"DB_MIN_CONNS",
	"DB_CONNECT_TIMEOUT",
	"DATABASE_URL",
	"AUTH_MODE",
	"AUTH_STATIC_TOKENS",
	"AI_PROVIDER",
	"AI_MODEL",
	"AI_BASE_URL",
	"AI_API_KEY",
	"AI_TIMEOUT",
	"AI_MAX_OUTPUT_TOKENS",
	"AI_DAILY_REQUEST_QUOTA",
	"AI_DAILY_TOKEN_QUOTA",
}

func clearEnv(t *testing.T) {
	t.Helper()
	for _, key := range configKeys {
		t.Setenv(key, "")
	}
}

func TestLoadDefaults(t *testing.T) {
	clearEnv(t)

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	if cfg.Env != config.Development {
		t.Errorf("env = %q, want development", cfg.Env)
	}
	if cfg.ServiceName != "seplatform-api" {
		t.Errorf("service name = %q, want seplatform-api", cfg.ServiceName)
	}
	if cfg.Version != "dev" {
		t.Errorf("version = %q, want dev", cfg.Version)
	}
	if cfg.HTTP.Host != "0.0.0.0" || cfg.HTTP.Port != "8080" {
		t.Errorf("address = %s:%s, want 0.0.0.0:8080", cfg.HTTP.Host, cfg.HTTP.Port)
	}
	if cfg.HTTP.ReadTimeout != 10*time.Second || cfg.HTTP.WriteTimeout != 15*time.Second || cfg.HTTP.IdleTimeout != 60*time.Second {
		t.Errorf("timeouts = %s/%s/%s, want 10s/15s/60s", cfg.HTTP.ReadTimeout, cfg.HTTP.WriteTimeout, cfg.HTTP.IdleTimeout)
	}
	if cfg.HTTP.BodyLimit != 4<<20 {
		t.Errorf("body limit = %d, want %d", cfg.HTTP.BodyLimit, 4<<20)
	}
	if cfg.Log.Level != slog.LevelInfo || !cfg.Log.JSON {
		t.Errorf("log = %s json=%v, want info json=true", cfg.Log.Level, cfg.Log.JSON)
	}
	if cfg.Database.URL != "" {
		t.Errorf("database url = %q, want empty", cfg.Database.URL)
	}
	if cfg.Database.MaxConns != 10 || cfg.Database.MinConns != 0 || cfg.Database.ConnectTimeout != 5*time.Second {
		t.Errorf("database pool = max %d min %d timeout %s, want 10/0/5s", cfg.Database.MaxConns, cfg.Database.MinConns, cfg.Database.ConnectTimeout)
	}
	if cfg.Auth.Mode != config.AuthModeNone || cfg.Auth.StaticTokens != "" {
		t.Errorf("auth = %q/%q, want none with no tokens", cfg.Auth.Mode, cfg.Auth.StaticTokens)
	}
	if cfg.AI.Provider != "" || cfg.AI.Model != "" || cfg.AI.BaseURL != "" || cfg.AI.APIKey != "" {
		t.Errorf("ai identity = %+v, want empty defaults", cfg.AI)
	}
	if cfg.AI.Timeout != 30*time.Second || cfg.AI.MaxOutputTokens != 0 || cfg.AI.DailyRequestQuota != 0 || cfg.AI.DailyTokenQuota != 0 {
		t.Errorf("ai limits = %+v, want 30s timeout and no limits", cfg.AI)
	}
}

func TestLoadReadsValues(t *testing.T) {
	clearEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("APP_NAME", "custom-api")
	t.Setenv("APP_VERSION", "1.2.3")
	t.Setenv("HTTP_HOST", "127.0.0.1")
	t.Setenv("HTTP_PORT", "9090")
	t.Setenv("HTTP_READ_TIMEOUT", "2s")
	t.Setenv("HTTP_WRITE_TIMEOUT", "3s")
	t.Setenv("HTTP_IDLE_TIMEOUT", "4s")
	t.Setenv("HTTP_BODY_LIMIT", "1024")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("LOG_FORMAT", "text")
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/db?sslmode=disable")
	t.Setenv("DB_MAX_CONNS", "20")
	t.Setenv("DB_MIN_CONNS", "2")
	t.Setenv("DB_CONNECT_TIMEOUT", "7s")
	t.Setenv("AUTH_MODE", "static")
	t.Setenv("AUTH_STATIC_TOKENS", "dev-alice:alice:alice@example.com:Alice:author")
	t.Setenv("AI_PROVIDER", "openai-compatible")
	t.Setenv("AI_MODEL", "tutor-model")
	t.Setenv("AI_BASE_URL", "https://ai.example.test/v1")
	t.Setenv("AI_API_KEY", "test-ai-key")
	t.Setenv("AI_TIMEOUT", "12s")
	t.Setenv("AI_MAX_OUTPUT_TOKENS", "512")
	t.Setenv("AI_DAILY_REQUEST_QUOTA", "40")
	t.Setenv("AI_DAILY_TOKEN_QUOTA", "20000")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	if cfg.Env != config.Production {
		t.Errorf("env = %q, want production", cfg.Env)
	}
	if cfg.ServiceName != "custom-api" || cfg.Version != "1.2.3" {
		t.Errorf("name/version = %q/%q, want custom-api/1.2.3", cfg.ServiceName, cfg.Version)
	}
	if cfg.HTTP.Address() != "127.0.0.1:9090" {
		t.Errorf("address = %q, want 127.0.0.1:9090", cfg.HTTP.Address())
	}
	if cfg.HTTP.ReadTimeout != 2*time.Second || cfg.HTTP.WriteTimeout != 3*time.Second || cfg.HTTP.IdleTimeout != 4*time.Second {
		t.Errorf("timeouts = %s/%s/%s, want 2s/3s/4s", cfg.HTTP.ReadTimeout, cfg.HTTP.WriteTimeout, cfg.HTTP.IdleTimeout)
	}
	if cfg.HTTP.BodyLimit != 1024 {
		t.Errorf("body limit = %d, want 1024", cfg.HTTP.BodyLimit)
	}
	if cfg.Log.Level != slog.LevelDebug || cfg.Log.JSON {
		t.Errorf("log = %s json=%v, want debug json=false", cfg.Log.Level, cfg.Log.JSON)
	}
	if cfg.Database.URL != "postgres://user:pass@localhost:5432/db?sslmode=disable" {
		t.Errorf("database url = %q, want the configured value", cfg.Database.URL)
	}
	if cfg.Database.MaxConns != 20 || cfg.Database.MinConns != 2 || cfg.Database.ConnectTimeout != 7*time.Second {
		t.Errorf("database pool = max %d min %d timeout %s, want 20/2/7s", cfg.Database.MaxConns, cfg.Database.MinConns, cfg.Database.ConnectTimeout)
	}
	if cfg.Auth.Mode != config.AuthModeStatic || cfg.Auth.StaticTokens != "dev-alice:alice:alice@example.com:Alice:author" {
		t.Errorf("auth = %q/%q, want static with the configured tokens", cfg.Auth.Mode, cfg.Auth.StaticTokens)
	}
	if cfg.AI.Provider != "openai-compatible" || cfg.AI.Model != "tutor-model" || cfg.AI.BaseURL != "https://ai.example.test/v1" || cfg.AI.APIKey != "test-ai-key" {
		t.Errorf("ai identity = %+v, want the configured values", cfg.AI)
	}
	if cfg.AI.Timeout != 12*time.Second || cfg.AI.MaxOutputTokens != 512 || cfg.AI.DailyRequestQuota != 40 || cfg.AI.DailyTokenQuota != 20000 {
		t.Errorf("ai limits = %+v, want 12s/512/40/20000", cfg.AI)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	cases := []struct {
		name    string
		key     string
		value   string
		wantErr string
	}{
		{name: "env", key: "APP_ENV", value: "staging", wantErr: "APP_ENV"},
		{name: "port zero", key: "HTTP_PORT", value: "0", wantErr: "HTTP_PORT"},
		{name: "port not a number", key: "HTTP_PORT", value: "abc", wantErr: "HTTP_PORT"},
		{name: "read timeout", key: "HTTP_READ_TIMEOUT", value: "soon", wantErr: "HTTP_READ_TIMEOUT"},
		{name: "write timeout", key: "HTTP_WRITE_TIMEOUT", value: "soon", wantErr: "HTTP_WRITE_TIMEOUT"},
		{name: "idle timeout", key: "HTTP_IDLE_TIMEOUT", value: "soon", wantErr: "HTTP_IDLE_TIMEOUT"},
		{name: "body limit zero", key: "HTTP_BODY_LIMIT", value: "0", wantErr: "HTTP_BODY_LIMIT"},
		{name: "log level", key: "LOG_LEVEL", value: "loud", wantErr: "LOG_LEVEL"},
		{name: "log format", key: "LOG_FORMAT", value: "xml", wantErr: "LOG_FORMAT"},
		{name: "max conns", key: "DB_MAX_CONNS", value: "0", wantErr: "DB_MAX_CONNS"},
		{name: "min conns above max", key: "DB_MIN_CONNS", value: "11", wantErr: "DB_MIN_CONNS"},
		{name: "connect timeout", key: "DB_CONNECT_TIMEOUT", value: "soon", wantErr: "DB_CONNECT_TIMEOUT"},
		{name: "auth mode", key: "AUTH_MODE", value: "oidc", wantErr: "AUTH_MODE"},
		{name: "static mode without tokens", key: "AUTH_MODE", value: "static", wantErr: "AUTH_STATIC_TOKENS"},
		{name: "ai timeout", key: "AI_TIMEOUT", value: "soon", wantErr: "AI_TIMEOUT"},
		{name: "ai max tokens negative", key: "AI_MAX_OUTPUT_TOKENS", value: "-1", wantErr: "AI_MAX_OUTPUT_TOKENS"},
		{name: "ai daily request quota negative", key: "AI_DAILY_REQUEST_QUOTA", value: "-1", wantErr: "AI_DAILY_REQUEST_QUOTA"},
		{name: "ai daily token quota negative", key: "AI_DAILY_TOKEN_QUOTA", value: "-1", wantErr: "AI_DAILY_TOKEN_QUOTA"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearEnv(t)
			t.Setenv(tc.key, tc.value)

			_, err := config.Load()
			if err == nil {
				t.Fatalf("expected an error for %s=%q, got nil", tc.key, tc.value)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %q, want it to name %s", err.Error(), tc.wantErr)
			}
		})
	}
}
