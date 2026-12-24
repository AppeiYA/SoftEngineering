// Package config reads the application configuration from environment
// variables. It applies defaults and rejects invalid values.
package config

import (
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// Environment is the deployment environment.
type Environment string

const (
	Development Environment = "development"
	Production  Environment = "production"
	Test        Environment = "test"
)

// Valid reports whether the environment is known.
func (e Environment) Valid() bool {
	return e == Development || e == Production || e == Test
}

// Config is the complete application configuration.
type Config struct {
	Env         Environment
	ServiceName string
	Version     string
	HTTP        HTTP
	Log         Log
	Database    Database
	Auth        Auth
	AI          AI
	Storage     Storage
}

// Storage holds the local file storage settings for source material bytes.
// The api and worker commands share the same directory.
type Storage struct {
	Dir string
}

// AI holds the language-model provider settings and the per-user daily
// quota. A zero quota or token limit means no limit. The provider name, model
// and base URL are empty until an AI provider is chosen.
type AI struct {
	Provider          string
	Model             string
	BaseURL           string
	APIKey            string
	Timeout           time.Duration
	MaxOutputTokens   int
	DailyRequestQuota int
	DailyTokenQuota   int
}

// Auth modes. "none" leaves authentication unconfigured, so the API refuses
// to start because the author routes must not be exposed without auth.
const (
	AuthModeNone   = "none"
	AuthModeStatic = "static"
)

// Auth holds the authentication settings. Mode selects the identity
// verifier adapter. StaticTokens is the token list for the local static
// verifier: entries separated by ";", each
// "token:subject:email:displayName:roles".
type Auth struct {
	Mode         string
	StaticTokens string
}

// Database holds the PostgreSQL settings. URL is empty when the database is
// not configured; commands that need a database reject an empty URL.
type Database struct {
	URL            string
	MaxConns       int
	MinConns       int
	ConnectTimeout time.Duration
}

// HTTP holds the HTTP server settings.
type HTTP struct {
	Host         string
	Port         string
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration
	BodyLimit    int
}

// Address is the host:port the server listens on.
func (h HTTP) Address() string {
	return net.JoinHostPort(h.Host, h.Port)
}

// Log holds the logging settings.
type Log struct {
	Level slog.Level
	JSON  bool
}

// Load reads the environment and returns a validated configuration.
func Load() (Config, error) {
	env := Environment(readString("APP_ENV", string(Development)))
	if !env.Valid() {
		return Config{}, fmt.Errorf("config: APP_ENV %q is not one of development, production, test", env)
	}

	port := readString("HTTP_PORT", "8080")
	if p, err := strconv.Atoi(port); err != nil || p < 1 || p > 65535 {
		return Config{}, fmt.Errorf("config: HTTP_PORT %q is not a valid port", port)
	}

	readTimeout, err := readDuration("HTTP_READ_TIMEOUT", 10*time.Second)
	if err != nil {
		return Config{}, err
	}
	writeTimeout, err := readDuration("HTTP_WRITE_TIMEOUT", 15*time.Second)
	if err != nil {
		return Config{}, err
	}
	idleTimeout, err := readDuration("HTTP_IDLE_TIMEOUT", 60*time.Second)
	if err != nil {
		return Config{}, err
	}

	bodyLimit, err := readInt("HTTP_BODY_LIMIT", 4<<20)
	if err != nil {
		return Config{}, err
	}
	if bodyLimit < 1 {
		return Config{}, fmt.Errorf("config: HTTP_BODY_LIMIT must be greater than zero")
	}

	logLevel, err := readLogLevel("LOG_LEVEL", slog.LevelInfo)
	if err != nil {
		return Config{}, err
	}
	logFormat := strings.ToLower(readString("LOG_FORMAT", "json"))
	if logFormat != "json" && logFormat != "text" {
		return Config{}, fmt.Errorf("config: LOG_FORMAT %q is not one of json, text", logFormat)
	}

	dbMaxConns, err := readInt("DB_MAX_CONNS", 10)
	if err != nil {
		return Config{}, err
	}
	dbMinConns, err := readInt("DB_MIN_CONNS", 0)
	if err != nil {
		return Config{}, err
	}
	if dbMaxConns < 1 {
		return Config{}, fmt.Errorf("config: DB_MAX_CONNS must be greater than zero")
	}
	if dbMinConns < 0 || dbMinConns > dbMaxConns {
		return Config{}, fmt.Errorf("config: DB_MIN_CONNS must be between zero and DB_MAX_CONNS")
	}
	dbConnectTimeout, err := readDuration("DB_CONNECT_TIMEOUT", 5*time.Second)
	if err != nil {
		return Config{}, err
	}

	authMode := strings.ToLower(readString("AUTH_MODE", AuthModeNone))
	if authMode != AuthModeNone && authMode != AuthModeStatic {
		return Config{}, fmt.Errorf("config: AUTH_MODE %q is not one of none, static", authMode)
	}
	authTokens := readRawString("AUTH_STATIC_TOKENS")
	if authMode == AuthModeStatic && strings.TrimSpace(authTokens) == "" {
		return Config{}, fmt.Errorf("config: AUTH_STATIC_TOKENS is required when AUTH_MODE=static")
	}

	aiTimeout, err := readDuration("AI_TIMEOUT", 30*time.Second)
	if err != nil {
		return Config{}, err
	}
	if aiTimeout <= 0 {
		return Config{}, fmt.Errorf("config: AI_TIMEOUT must be greater than zero")
	}
	aiMaxTokens, err := readInt("AI_MAX_OUTPUT_TOKENS", 0)
	if err != nil {
		return Config{}, err
	}
	if aiMaxTokens < 0 {
		return Config{}, fmt.Errorf("config: AI_MAX_OUTPUT_TOKENS must not be negative")
	}
	aiDailyRequests, err := readInt("AI_DAILY_REQUEST_QUOTA", 0)
	if err != nil {
		return Config{}, err
	}
	if aiDailyRequests < 0 {
		return Config{}, fmt.Errorf("config: AI_DAILY_REQUEST_QUOTA must not be negative")
	}
	aiDailyTokens, err := readInt("AI_DAILY_TOKEN_QUOTA", 0)
	if err != nil {
		return Config{}, err
	}
	if aiDailyTokens < 0 {
		return Config{}, fmt.Errorf("config: AI_DAILY_TOKEN_QUOTA must not be negative")
	}

	storageDir := readString("FILE_STORAGE_DIR", "var/source-files")

	return Config{
		Env:         env,
		ServiceName: readString("APP_NAME", "seplatform-api"),
		Version:     readString("APP_VERSION", "dev"),
		HTTP: HTTP{
			Host:         readString("HTTP_HOST", "0.0.0.0"),
			Port:         port,
			ReadTimeout:  readTimeout,
			WriteTimeout: writeTimeout,
			IdleTimeout:  idleTimeout,
			BodyLimit:    bodyLimit,
		},
		Log: Log{
			Level: logLevel,
			JSON:  logFormat == "json",
		},
		Database: Database{
			URL:            readString("DATABASE_URL", ""),
			MaxConns:       dbMaxConns,
			MinConns:       dbMinConns,
			ConnectTimeout: dbConnectTimeout,
		},
		Auth: Auth{
			Mode:         authMode,
			StaticTokens: authTokens,
		},
		Storage: Storage{
			Dir: storageDir,
		},
		AI: AI{
			Provider:          readString("AI_PROVIDER", ""),
			Model:             readString("AI_MODEL", ""),
			BaseURL:           readString("AI_BASE_URL", ""),
			APIKey:            readString("AI_API_KEY", ""),
			Timeout:           aiTimeout,
			MaxOutputTokens:   aiMaxTokens,
			DailyRequestQuota: aiDailyRequests,
			DailyTokenQuota:   aiDailyTokens,
		},
	}, nil
}

func readString(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

// readRawString reads a value without trimming, so a format that uses
// spacing stays exactly as configured. A value of only spaces counts as empty.
func readRawString(key string) string {
	value := os.Getenv(key)
	if strings.TrimSpace(value) == "" {
		return ""
	}
	return value
}

func readDuration(key string, fallback time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("config: %s %q is not a duration such as 10s: %w", key, raw, err)
	}
	return d, nil
}

func readInt(key string, fallback int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("config: %s %q is not a number: %w", key, raw, err)
	}
	return n, nil
}

func readLogLevel(key string, fallback slog.Level) (slog.Level, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(raw)); err != nil {
		return 0, fmt.Errorf("config: %s %q is not one of debug, info, warn, error", key, raw)
	}
	return level, nil
}
