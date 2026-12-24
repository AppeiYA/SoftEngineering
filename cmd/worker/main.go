// Command worker runs background jobs. It claims jobs from the PostgreSQL
// job queue, dispatches them to the matching use case and marks each job done
// or failed. Today the only job type is one source extraction attempt.
//
// It reads the same environment as the api command, so both processes share
// DATABASE_URL and FILE_STORAGE_DIR. Run it beside the api process; it exits
// cleanly on SIGINT or SIGTERM.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/seplatform/backend/internal/adapters/outbound/extractor"
	"github.com/seplatform/backend/internal/adapters/outbound/filestore"
	"github.com/seplatform/backend/internal/adapters/outbound/logging"
	"github.com/seplatform/backend/internal/adapters/outbound/postgres"
	"github.com/seplatform/backend/internal/config"
	sourceextractionusecase "github.com/seplatform/backend/internal/usecases/sourceextraction"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "worker: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	if strings.TrimSpace(cfg.Database.URL) == "" {
		return fmt.Errorf("config: DATABASE_URL is required by the worker command")
	}

	logger := logging.New(logging.Options{
		Level:       cfg.Log.Level,
		JSON:        cfg.Log.JSON,
		ServiceName: cfg.ServiceName + "-worker",
		Version:     cfg.Version,
	})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.OpenPool(
		ctx,
		cfg.Database.URL,
		int32(cfg.Database.MaxConns),
		int32(cfg.Database.MinConns),
		cfg.Database.ConnectTimeout,
	)
	if err != nil {
		return err
	}
	defer pool.Close()

	files, err := filestore.NewLocal(cfg.Storage.Dir)
	if err != nil {
		return err
	}

	sourceRepo := postgres.NewReferenceSourceRepository(pool)
	extractionRepo := postgres.NewSourceExtractionRepository(pool)
	queue := postgres.NewPostgresJobQueue(pool, 5)

	process := sourceextractionusecase.NewProcess(sourceRepo, extractionRepo, files, extractor.NewText(), time.Now)
	worker := sourceextractionusecase.NewWorker(queue, process, logger, "")

	logger.Info(ctx, "starting worker", "env", string(cfg.Env))
	return worker.Run(ctx)
}
