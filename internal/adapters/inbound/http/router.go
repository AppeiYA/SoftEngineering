package http

import "github.com/gofiber/fiber/v3"

// registerRoutes connects URL paths to handlers.
func (s *Server) registerRoutes(health *HealthHandler) {
	s.app.Get("/health", health.Check)

	s.app.Use(func(c fiber.Ctx) error {
		return fiber.ErrNotFound
	})
}
