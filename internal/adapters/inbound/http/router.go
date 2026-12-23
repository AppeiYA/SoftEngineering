package http

import (
	"context"
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/seplatform/backend/internal/config"
)

// developmentCourseRoutes lists the unauthenticated Course routes that Phase
// 1 registers only in development. Phase 3 replaces them with authenticated
// routes. Production startup fails while they have no authentication.
var developmentCourseRoutes = []string{
	"POST /courses",
	"GET /courses",
	"GET /courses/:courseID",
	"PATCH /courses/:courseID",
	"POST /courses/:courseID/chapters",
	"PATCH /courses/:courseID/chapters/:chapterID",
	"POST /courses/:courseID/chapters/:chapterID/move",
	"DELETE /courses/:courseID/chapters/:chapterID",
	"POST /courses/:courseID/chapters/:chapterID/publish",
	"POST /courses/:courseID/chapters/:chapterID/unpublish",
	"POST /courses/:courseID/publish",
	"POST /courses/:courseID/unpublish",
}

// registerRoutes connects URL paths to handlers. Health, readiness and the
// public catalog routes are always registered, because they need no
// authentication. The unauthenticated Course route group is registered only
// for explicit development (or in tests through the explicit option).
func (s *Server) registerRoutes(deps Dependencies) error {
	s.app.Get("/health", NewHealthHandler(deps.Health).Check)
	s.app.Get("/ready", NewReadyHandler(deps.Readiness).Ready)

	// Public catalog routes: published courses only, no authentication.
	public := deps.PublicCourses
	s.app.Get("/public/courses", public.List)
	s.app.Get("/public/courses/:courseID", public.Get)

	registerCourses, err := s.allowCourseRoutes(deps)
	if err != nil {
		return err
	}
	if registerCourses {
		// Development-only route group: unauthenticated until Phase 3.
		h := deps.Courses
		s.app.Post("/courses", h.Create)
		s.app.Get("/courses", h.List)
		s.app.Get("/courses/:courseID", h.Get)
		s.app.Patch("/courses/:courseID", h.UpdateDetails)
		s.app.Post("/courses/:courseID/chapters", h.AddChapter)
		s.app.Patch("/courses/:courseID/chapters/:chapterID", h.RenameChapter)
		s.app.Post("/courses/:courseID/chapters/:chapterID/move", h.MoveChapter)
		s.app.Delete("/courses/:courseID/chapters/:chapterID", h.RemoveChapter)
		s.app.Post("/courses/:courseID/chapters/:chapterID/publish", h.PublishChapter)
		s.app.Post("/courses/:courseID/chapters/:chapterID/unpublish", h.UnpublishChapter)
		s.app.Post("/courses/:courseID/publish", h.PublishCourse)
		s.app.Post("/courses/:courseID/unpublish", h.UnpublishCourse)
	}

	s.app.Use(func(c fiber.Ctx) error {
		return fiber.ErrNotFound
	})
	return nil
}

// allowCourseRoutes decides whether the development-only Course routes may
// be registered.
// Missing dependencies and missing authentication fail startup; they never
// produce a smaller route set without an error.
func (s *Server) allowCourseRoutes(deps Dependencies) (bool, error) {
	routes := strings.Join(developmentCourseRoutes, ", ")

	switch s.env {
	case config.Development:
		if deps.Courses == nil {
			return false, fmt.Errorf("http: course routes are required in development but the course use cases are missing")
		}
		s.logger.Warn(context.Background(),
			"unauthenticated course routes are registered for development only",
			"routes", routes,
		)
		return true, nil

	case config.Production:
		return false, fmt.Errorf(
			"http: authentication is not configured; refusing to expose unauthenticated course routes in production: %s",
			routes,
		)

	default:
		if deps.AllowDevelopmentRoutes {
			if deps.Courses == nil {
				return false, fmt.Errorf("http: development route set is incomplete: the course use cases are missing")
			}
			return true, nil
		}
		if deps.Courses != nil {
			return false, fmt.Errorf(
				"http: authentication is not configured; refusing to expose unauthenticated course routes: %s",
				routes,
			)
		}
		return false, nil
	}
}
