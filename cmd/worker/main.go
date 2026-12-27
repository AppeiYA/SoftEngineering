// Command worker runs background jobs. It claims jobs from the PostgreSQL
// job queue and dispatches them to the matching use case: one source
// extraction attempt or one source analysis attempt.
//
// It reads the same environment as the api command, so both processes share
// DATABASE_URL, FILE_STORAGE_DIR and the AI settings. Run it beside the api
// process; it exits cleanly on SIGINT or SIGTERM.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/seplatform/backend/internal/adapters/outbound/aihttp"
	"github.com/seplatform/backend/internal/adapters/outbound/extractor"
	"github.com/seplatform/backend/internal/adapters/outbound/filestore"
	"github.com/seplatform/backend/internal/adapters/outbound/idgen"
	"github.com/seplatform/backend/internal/adapters/outbound/logging"
	"github.com/seplatform/backend/internal/adapters/outbound/postgres"
	"github.com/seplatform/backend/internal/config"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	aiusecase "github.com/seplatform/backend/internal/usecases/ai"
	"github.com/seplatform/backend/internal/usecases/jobworker"
	sourceanalysisusecase "github.com/seplatform/backend/internal/usecases/sourceanalysis"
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
	ids := idgen.NewUUIDGenerator()
	clock := time.Now

	sourceRepo := postgres.NewReferenceSourceRepository(pool)
	extractionRepo := postgres.NewSourceExtractionRepository(pool)
	analysisRepo := postgres.NewSourceAnalysisRepository(pool)
	queue := postgres.NewPostgresJobQueue(pool, 5)

	var languageModel outbound.LanguageModel
	if strings.TrimSpace(cfg.AI.BaseURL) != "" {
		languageModel, err = aihttp.NewClient(aihttp.Options{
			BaseURL: cfg.AI.BaseURL,
			APIKey:  cfg.AI.APIKey,
			Timeout: cfg.AI.Timeout,
		})
		if err != nil {
			return err
		}
	}
	aiCompletion := aiusecase.NewComplete(
		languageModel,
		postgres.NewAIUsageRepository(pool),
		ids,
		clock,
		logger,
		cfg.AI.Provider,
		cfg.AI.Model,
		aiusecase.Quota{DailyRequests: cfg.AI.DailyRequestQuota, DailyTokens: cfg.AI.DailyTokenQuota},
	)

	processExtraction := sourceextractionusecase.NewProcess(sourceRepo, extractionRepo, files, extractor.NewText(), clock)
	processAnalysis := sourceanalysisusecase.NewProcess(analysisRepo, extractionRepo, sourceRepo, files, aiCompletion, ids, clock)

	worker, err := jobworker.NewWorker(queue, logger, "source-worker",
		jobworker.Handler{
			Type: sourceextractionusecase.ExtractionJobType,
			Handle: func(ctx context.Context, payload []byte) error {
				extractionID, err := sourceextractionusecase.DecodeExtractionJob(payload)
				if err != nil {
					return fmt.Errorf("decode extraction job: %w", err)
				}
				if extractionID == "" {
					return fmt.Errorf("extraction job has no extraction id")
				}
				_, err = processExtraction.Process(ctx, inbound.ProcessSourceExtractionInput{ExtractionID: extractionID})
				return err
			},
		},
		jobworker.Handler{
			Type: sourceanalysisusecase.AnalysisJobType,
			Handle: func(ctx context.Context, payload []byte) error {
				analysisID, err := sourceanalysisusecase.DecodeAnalysisJob(payload)
				if err != nil {
					return fmt.Errorf("decode analysis job: %w", err)
				}
				if analysisID == "" {
					return fmt.Errorf("analysis job has no analysis id")
				}
				_, err = processAnalysis.Process(ctx, inbound.ProcessSourceAnalysisInput{AnalysisID: analysisID})
				return err
			},
		},
	)
	if err != nil {
		return err
	}

	logger.Info(ctx, "starting worker", "env", string(cfg.Env))
	return worker.Run(ctx)
}
