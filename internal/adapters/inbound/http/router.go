package http

import "github.com/gofiber/fiber/v3"

// authorCourseRoutes lists the authenticated author routes. They live under
// /me/courses and are owner-checked in the use cases. The list is kept for
// tests that prove the route set is complete and for startup error messages.
var authorCourseRoutes = []string{
	"POST /me/courses",
	"GET /me/courses",
	"GET /me/courses/:courseID",
	"PATCH /me/courses/:courseID",
	"POST /me/courses/:courseID/chapters",
	"PATCH /me/courses/:courseID/chapters/:chapterID",
	"POST /me/courses/:courseID/chapters/:chapterID/move",
	"DELETE /me/courses/:courseID/chapters/:chapterID",
	"POST /me/courses/:courseID/chapters/:chapterID/publish",
	"POST /me/courses/:courseID/chapters/:chapterID/unpublish",
	"POST /me/courses/:courseID/publish",
	"POST /me/courses/:courseID/unpublish",
}

// AuthorCourseRoutes returns a copy of the authenticated author route list.
// cmd/api uses it in the startup error when authentication is not configured.
func AuthorCourseRoutes() []string {
	out := make([]string, len(authorCourseRoutes))
	copy(out, authorCourseRoutes)
	return out
}

// registerRoutes connects URL paths to handlers.
//
// Health, readiness and the public catalog routes need no authentication and
// are always registered. The author routes under /me/courses always require
// authentication and are registered in every environment.
func (s *Server) registerRoutes(deps Dependencies) error {
	s.app.Get("/health", NewHealthHandler(deps.Health).Check)
	s.app.Get("/ready", NewReadyHandler(deps.Readiness).Ready)

	// Public catalog routes: published courses only, no authentication.
	public := deps.PublicCourses
	s.app.Get("/public/courses", public.List)
	s.app.Get("/public/courses/:courseID", public.Get)

	// Authenticated author routes: every route requires a Bearer token and
	// owner-checked use cases.
	author := s.app.Group("/me", authenticate(deps.Authenticator))
	h := deps.Courses
	author.Post("/courses", h.Create)
	author.Get("/courses", h.List)
	author.Get("/courses/:courseID", h.Get)
	author.Patch("/courses/:courseID", h.UpdateDetails)
	author.Post("/courses/:courseID/chapters", h.AddChapter)
	author.Patch("/courses/:courseID/chapters/:chapterID", h.RenameChapter)
	author.Post("/courses/:courseID/chapters/:chapterID/move", h.MoveChapter)
	author.Delete("/courses/:courseID/chapters/:chapterID", h.RemoveChapter)
	author.Post("/courses/:courseID/chapters/:chapterID/publish", h.PublishChapter)
	author.Post("/courses/:courseID/chapters/:chapterID/unpublish", h.UnpublishChapter)
	author.Post("/courses/:courseID/publish", h.PublishCourse)
	author.Post("/courses/:courseID/unpublish", h.UnpublishCourse)

	s.app.Use(func(c fiber.Ctx) error {
		return fiber.ErrNotFound
	})
	return nil
}
