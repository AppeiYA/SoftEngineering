// Command api starts the HTTP API. It reads the configuration, opens the
// PostgreSQL pool, wires the Phase 1 use cases and adapters, and runs the
// server until it receives SIGINT or SIGTERM.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	httpadapter "github.com/seplatform/backend/internal/adapters/inbound/http"
	"github.com/seplatform/backend/internal/adapters/outbound/aihttp"
	"github.com/seplatform/backend/internal/adapters/outbound/authstatic"
	"github.com/seplatform/backend/internal/adapters/outbound/extractor"
	"github.com/seplatform/backend/internal/adapters/outbound/filestore"
	"github.com/seplatform/backend/internal/adapters/outbound/idgen"
	"github.com/seplatform/backend/internal/adapters/outbound/logging"
	"github.com/seplatform/backend/internal/adapters/outbound/postgres"
	"github.com/seplatform/backend/internal/config"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	aiusecase "github.com/seplatform/backend/internal/usecases/ai"
	authusecase "github.com/seplatform/backend/internal/usecases/auth"
	catalogusecase "github.com/seplatform/backend/internal/usecases/catalog"
	courseusecase "github.com/seplatform/backend/internal/usecases/course"
	healthusecase "github.com/seplatform/backend/internal/usecases/health"
	lessonusecase "github.com/seplatform/backend/internal/usecases/lesson"
	sourceusecase "github.com/seplatform/backend/internal/usecases/source"
	sourceanalysisusecase "github.com/seplatform/backend/internal/usecases/sourceanalysis"
	sourceextractionusecase "github.com/seplatform/backend/internal/usecases/sourceextraction"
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

	if strings.TrimSpace(cfg.Database.URL) == "" {
		return fmt.Errorf("config: DATABASE_URL is required by the api command")
	}

	logger := logging.New(logging.Options{
		Level:       cfg.Log.Level,
		JSON:        cfg.Log.JSON,
		ServiceName: cfg.ServiceName,
		Version:     cfg.Version,
	})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Phase 3 wires the PostgreSQL pool, the user repository, the identity
	// verifier, the Course adapters and the auth use case. Lesson, source,
	// extraction, job queue and worker adapters are wired in their own phases.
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
	// The pool closes after Listen returns, also when the listener fails to
	// start or the server fails to build.
	defer pool.Close()

	courseRepo := postgres.NewCourseRepository(pool)
	publishedReader := postgres.NewPublishedCourseRepository(pool)
	lessonRepo := postgres.NewLessonRepository(pool)
	publishedLessonReader := postgres.NewPublishedLessonRepository(pool)
	ids := idgen.NewUUIDGenerator()
	clock := time.Now

	// Authentication is required: without a verifier the HTTP server refuses
	// to register the author routes. A hosted OIDC verifier is another adapter
	// behind the same port.
	var authenticator inbound.Authenticator
	switch cfg.Auth.Mode {
	case config.AuthModeStatic:
		verifier, err := authstatic.NewStaticVerifier(cfg.Auth.StaticTokens)
		if err != nil {
			return err
		}
		userRepo := postgres.NewUserRepository(pool)
		authenticator = authusecase.NewAuthenticate(verifier, userRepo, ids, clock)
	case config.AuthModeNone:
		return fmt.Errorf("config: AUTH_MODE is not configured; authentication is required to protect the author routes (%s)", strings.Join(httpadapter.AuthorCourseRoutes(), ", "))
	default:
		return fmt.Errorf("config: AUTH_MODE %q is not supported", cfg.Auth.Mode)
	}

	courseHandler, err := httpadapter.NewCourseHandler(httpadapter.CourseDependencies{
		Create:           courseusecase.NewCreateCourse(courseRepo, ids, clock),
		List:             courseusecase.NewListCourses(courseRepo),
		Get:              courseusecase.NewGetCourse(courseRepo),
		UpdateDetails:    courseusecase.NewUpdateCourseDetails(courseRepo, clock),
		AddChapter:       courseusecase.NewAddChapter(courseRepo, ids, clock),
		RenameChapter:    courseusecase.NewRenameChapter(courseRepo, clock),
		MoveChapter:      courseusecase.NewMoveChapter(courseRepo, clock),
		RemoveChapter:    courseusecase.NewRemoveChapter(courseRepo, clock),
		PublishChapter:   courseusecase.NewPublishChapter(courseRepo, clock),
		UnpublishChapter: courseusecase.NewUnpublishChapter(courseRepo, clock),
		PublishCourse:    courseusecase.NewPublishCourse(courseRepo, clock),
		UnpublishCourse:  courseusecase.NewUnpublishCourse(courseRepo, clock),
	})
	if err != nil {
		return err
	}

	publicCourseHandler, err := httpadapter.NewPublicCourseHandler(httpadapter.PublicCourseDependencies{
		List: catalogusecase.NewListPublicCourses(publishedReader),
		Get:  catalogusecase.NewGetPublicCourse(publishedReader),
	})
	if err != nil {
		return err
	}

	lessonAuthor := lessonusecase.NewAuthor(lessonRepo, courseRepo, ids, clock)
	lessonHandler, err := httpadapter.NewLessonHandler(lessonAuthor)
	if err != nil {
		return err
	}
	publicLessonHandler, err := httpadapter.NewPublicLessonHandler(lessonusecase.NewPublicReader(publishedLessonReader))
	if err != nil {
		return err
	}

	// Reference sources and extraction. Uploaded bytes live in the local file
	// store; the worker command reads the same directory.
	sourceRepo := postgres.NewReferenceSourceRepository(pool)
	extractionRepo := postgres.NewSourceExtractionRepository(pool)
	queue := postgres.NewPostgresJobQueue(pool, 5)
	files, err := filestore.NewLocal(cfg.Storage.Dir)
	if err != nil {
		return err
	}
	sourceHandler, err := httpadapter.NewSourceHandler(httpadapter.SourceDependencies{
		Register:       sourceusecase.NewRegisterSource(sourceRepo, ids, clock),
		Update:         sourceusecase.NewUpdateSource(sourceRepo, clock),
		Archive:        sourceusecase.NewArchiveSource(sourceRepo, clock),
		Get:            sourceusecase.NewGetSource(sourceRepo),
		List:           sourceusecase.NewListSources(sourceRepo),
		AddAsset:       sourceusecase.NewAddSourceAsset(sourceRepo, ids, clock),
		SupersedeAsset: sourceusecase.NewSupersedeSourceAsset(sourceRepo, clock),
		Files:          files,
		IDs:            ids,
	})
	if err != nil {
		return err
	}
	extractionHandler, err := httpadapter.NewExtractionHandler(httpadapter.ExtractionDependencies{
		Start:   sourceextractionusecase.NewStart(sourceRepo, extractionRepo, ids, queue, clock),
		Get:     sourceextractionusecase.NewGet(extractionRepo, sourceRepo),
		List:    sourceextractionusecase.NewList(extractionRepo, sourceRepo),
		Process: sourceextractionusecase.NewProcess(sourceRepo, extractionRepo, files, extractor.NewText(), clock),
	})
	if err != nil {
		return err
	}

	// The shared AI port. Without a configured provider the adapter is absent
	// and the completion use case answers ai_not_configured; no vendor SDK is
	// linked into the binary.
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

	analysisRepo := postgres.NewSourceAnalysisRepository(pool)
	analysisHandler, err := httpadapter.NewAnalysisHandler(httpadapter.AnalysisDependencies{
		Start:   sourceanalysisusecase.NewStart(analysisRepo, extractionRepo, sourceRepo, ids, queue, clock),
		Get:     sourceanalysisusecase.NewGet(analysisRepo),
		List:    sourceanalysisusecase.NewList(analysisRepo, extractionRepo, sourceRepo),
		Process: sourceanalysisusecase.NewProcess(analysisRepo, extractionRepo, sourceRepo, files, aiCompletion, ids, clock),
	})
	if err != nil {
		return err
	}

	healthCheck := healthusecase.NewServiceHealth(
		cfg.ServiceName,
		cfg.Version,
		time.Now(),
		time.Now,
		logger,
	)
	readiness := healthusecase.NewServiceReadiness(pool)

	server, err := httpadapter.NewServer(cfg, httpadapter.Dependencies{
		Health:        healthCheck,
		Readiness:     readiness,
		PublicCourses: publicCourseHandler,
		PublicLessons: publicLessonHandler,
		Authenticator: authenticator,
		Courses:       courseHandler,
		Lessons:       lessonHandler,
		Sources:       sourceHandler,
		Extractions:   extractionHandler,
		Analyses:      analysisHandler,
		Logger:        logger,
	})
	if err != nil {
		return err
	}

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
