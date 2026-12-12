// Package http is the inbound HTTP adapter. It builds the Fiber application,
// wires the middleware and moves requests to the use cases. It holds no
// business logic.
package http

import (
	"context"
	"errors"
	"fmt"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/gofiber/fiber/v3/middleware/requestid"

	"github.com/seplatform/backend/internal/config"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// Server is the HTTP server of the application.
type Server struct {
	app    *fiber.App
	logger outbound.Logger
}

// NewServer builds the Fiber app and its routes.
func NewServer(cfg config.Config, healthCheck inbound.HealthCheck, logger outbound.Logger) *Server {
	server := &Server{logger: logger}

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
	server.app.Use(requestLogger(logger))

	server.registerRoutes(NewHealthHandler(healthCheck, logger))
	return server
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

// handleError turns errors into JSON responses. Unknown errors stay private
// and are logged.
func (s *Server) handleError(c fiber.Ctx, err error) error {
	status := fiber.StatusInternalServerError
	message := "internal server error"

	var fiberErr *fiber.Error
	if errors.As(err, &fiberErr) {
		status = fiberErr.Code
		message = fiberErr.Message
	} else {
		s.logger.Error(c.Context(), "unhandled request error", "error", err.Error())
	}

	return c.Status(status).JSON(errorResponse{Error: message})
}
