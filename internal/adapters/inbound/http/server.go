// Package http is the inbound HTTP adapter. It builds the Fiber application,
// wires the middleware and moves requests to the use cases. It holds no
// business logic.
package http

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/gofiber/fiber/v3/middleware/requestid"

	"github.com/seplatform/backend/internal/config"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
	"github.com/seplatform/backend/internal/shared/response"
)

// Dependencies holds everything the HTTP adapter needs to serve requests.
type Dependencies struct {
	Health        inbound.HealthCheck
	Readiness     inbound.ReadinessChecker
	PublicCourses *PublicCourseHandler
	PublicLessons *PublicLessonHandler
	Authenticator inbound.Authenticator
	Courses       *CourseHandler
	Lessons       *LessonHandler
	Sources       *SourceHandler
	Extractions   *ExtractionHandler
	Analyses      *AnalysisHandler
	Logger        outbound.Logger
}

// Server is the HTTP server of the application.
type Server struct {
	app    *fiber.App
	env    config.Environment
	logger outbound.Logger
}

// NewServer builds the Fiber app and its routes. It returns an error when a
// required dependency is missing or when the environment guard refuses to
// expose routes without authentication.
func NewServer(cfg config.Config, deps Dependencies) (*Server, error) {
	if deps.Logger == nil {
		return nil, fmt.Errorf("http: logger is required")
	}
	if deps.Health == nil {
		return nil, fmt.Errorf("http: health check is required")
	}
	if deps.Readiness == nil {
		return nil, fmt.Errorf("http: readiness checker is required")
	}
	if deps.PublicCourses == nil {
		return nil, fmt.Errorf("http: public course handler is required")
	}
	if deps.Authenticator == nil {
		return nil, fmt.Errorf("http: an authentication adapter is required to protect the author routes: %s", strings.Join(authorCourseRoutes, ", "))
	}
	if deps.Courses == nil {
		return nil, fmt.Errorf("http: course use cases are required for the author routes: %s", strings.Join(authorCourseRoutes, ", "))
	}
	if deps.PublicLessons == nil {
		return nil, fmt.Errorf("http: public lesson handler is required")
	}
	if deps.Lessons == nil {
		return nil, fmt.Errorf("http: lesson use cases are required for the author routes: %s", strings.Join(authorLessonRoutes, ", "))
	}
	if deps.Sources == nil {
		return nil, fmt.Errorf("http: source use cases are required for the author routes: %s", strings.Join(authorSourceRoutes, ", "))
	}
	if deps.Extractions == nil {
		return nil, fmt.Errorf("http: extraction use cases are required for the author routes: %s", strings.Join(authorSourceRoutes, ", "))
	}
	if deps.Analyses == nil {
		return nil, fmt.Errorf("http: analysis use cases are required for the author routes: %s", strings.Join(authorSourceRoutes, ", "))
	}

	server := &Server{env: cfg.Env, logger: deps.Logger}

	server.app = fiber.New(fiber.Config{
		AppName:       cfg.ServiceName,
		ReadTimeout:   cfg.HTTP.ReadTimeout,
		WriteTimeout:  cfg.HTTP.WriteTimeout,
		IdleTimeout:   cfg.HTTP.IdleTimeout,
		BodyLimit:     cfg.HTTP.BodyLimit,
		ErrorHandler:  server.handleError,
		CaseSensitive: true,
		StrictRouting: true,
	})

	server.app.Use(requestid.New())
	server.app.Use(recover.New(recover.Config{EnableStackTrace: cfg.Env == config.Development}))
	server.app.Use(requestLogger(deps.Logger))

	if err := server.registerRoutes(deps); err != nil {
		return nil, err
	}
	return server, nil
}

// App returns the Fiber app. Tests use it with app.Test.
func (s *Server) App() *fiber.App {
	return s.app
}

// Listen starts the server and blocks until ctx is canceled. It then stops
// the server and lets in-flight requests finish.
func (s *Server) Listen(addr string, ctx context.Context) error {
	err := s.app.Listen(addr, fiber.ListenConfig{
		GracefulContext:       ctx,
		DisableStartupMessage: true,
	})
	if err != nil {
		return fmt.Errorf("listen on %s: %w", addr, err)
	}
	return nil
}

// handleError turns errors into the standard error response. Unknown errors
// keep a private message and are logged.
func (s *Server) handleError(c fiber.Ctx, err error) error {
	var fiberErr *fiber.Error
	if !errors.As(err, &fiberErr) && customerrors.IsInternal(err) {
		s.logger.Error(c.Context(), "unhandled request error", "error", err.Error())
	}

	return response.Error(c, err)
}
