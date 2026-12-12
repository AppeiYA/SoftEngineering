// Command api starts the HTTP API. It reads the configuration, builds the
// logger, wires the use cases and adapters, and runs the server until it
// receives SIGINT or SIGTERM.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	httpadapter "github.com/seplatform/backend/internal/adapters/inbound/http"
	"github.com/seplatform/backend/internal/adapters/outbound/logging"
	"github.com/seplatform/backend/internal/config"
	healthusecase "github.com/seplatform/backend/internal/usecases/health"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "api: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := logging.New(logging.Options{
		Level:       cfg.Log.Level,
		JSON:        cfg.Log.JSON,
		ServiceName: cfg.ServiceName,
		Version:     cfg.Version,
	})

	// Outbound adapters are added here as the platform grows (PostgreSQL,
	// cache, mailer). They are passed to use cases as interfaces.

	// Use cases.
	healthCheck := healthusecase.NewServiceHealth(
		cfg.ServiceName,
		cfg.Version,
		time.Now(),
		time.Now,
		logger,
	)

	// Inbound adapter.
	server := httpadapter.NewServer(cfg, healthCheck, logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Info(ctx, "starting api",
		"env", string(cfg.Env),
		"address", cfg.HTTP.Address(),
	)

	if err := server.Listen(cfg.HTTP.Address(), ctx); err != nil {
		return err
	}

	logger.Info(context.Background(), "api stopped")
	return nil
}
