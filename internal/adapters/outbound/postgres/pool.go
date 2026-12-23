package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/seplatform/backend/internal/ports/outbound"
)

// The pool answers the readiness ping. Ping is a method of pgxpool.Pool.
var _ outbound.Pinger = (*pgxpool.Pool)(nil)

// OpenPool opens a connection pool and checks that the database answers.
// The caller owns the pool and must close it.
func OpenPool(ctx context.Context, url string, maxConns, minConns int32, connectTimeout time.Duration) (*pgxpool.Pool, error) {
	if url == "" {
		return nil, fmt.Errorf("postgres: database url is empty")
	}
	if maxConns < 1 {
		return nil, fmt.Errorf("postgres: max connections must be positive, got %d", maxConns)
	}
	if minConns < 0 || minConns > maxConns {
		return nil, fmt.Errorf("postgres: min connections must be between zero and %d, got %d", maxConns, minConns)
	}

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("postgres: parse database url: %w", err)
	}
	cfg.MaxConns = maxConns
	cfg.MinConns = minConns
	if connectTimeout > 0 {
		cfg.ConnConfig.ConnectTimeout = connectTimeout
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("postgres: open pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres: ping database: %w", err)
	}

	return pool, nil
}
