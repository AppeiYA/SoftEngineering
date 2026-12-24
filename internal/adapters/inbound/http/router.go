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

// authorLessonRoutes lists the authenticated author lesson routes. They live
// under /me and are owner-checked in the use cases.
var authorLessonRoutes = []string{
	"POST /me/courses/:courseID/chapters/:chapterID/lessons",
	"GET /me/courses/:courseID/chapters/:chapterID/lessons",
	"GET /me/lessons/:lessonID",
	"PATCH /me/lessons/:lessonID/versions/:versionNumber/content",
	"POST /me/lessons/:lessonID/versions/:versionNumber/objectives",
	"PATCH /me/lessons/:lessonID/versions/:versionNumber/objectives/:objectiveID",
	"DELETE /me/lessons/:lessonID/versions/:versionNumber/objectives/:objectiveID",
	"POST /me/lessons/:lessonID/versions/:versionNumber/sections",
	"PATCH /me/lessons/:lessonID/versions/:versionNumber/sections/:sectionID",
	"POST /me/lessons/:lessonID/versions/:versionNumber/sections/:sectionID/move",
	"DELETE /me/lessons/:lessonID/versions/:versionNumber/sections/:sectionID",
	"POST /me/lessons/:lessonID/versions/:versionNumber/sections/:sectionID/blocks",
	"PATCH /me/lessons/:lessonID/versions/:versionNumber/sections/:sectionID/blocks/:blockID",
	"POST /me/lessons/:lessonID/versions/:versionNumber/sections/:sectionID/blocks/:blockID/move",
	"DELETE /me/lessons/:lessonID/versions/:versionNumber/sections/:sectionID/blocks/:blockID",
	"POST /me/lessons/:lessonID/versions/:versionNumber/submit",
	"POST /me/lessons/:lessonID/versions/:versionNumber/approve",
	"POST /me/lessons/:lessonID/versions/:versionNumber/reject",
	"POST /me/lessons/:lessonID/versions/:versionNumber/return-to-draft",
	"POST /me/lessons/:lessonID/versions/:versionNumber/publish",
	"POST /me/lessons/:lessonID/drafts",
}

// AuthorLessonRoutes returns a copy of the authenticated author lesson route
// list.
func AuthorLessonRoutes() []string {
	out := make([]string, len(authorLessonRoutes))
	copy(out, authorLessonRoutes)
	return out
}

// authorSourceRoutes lists the authenticated reference source and extraction
// routes. They live under /me and are registered in every environment.
var authorSourceRoutes = []string{
	"POST /me/sources",
	"GET /me/sources",
	"GET /me/sources/:sourceID",
	"PATCH /me/sources/:sourceID",
	"POST /me/sources/:sourceID/archive",
	"POST /me/sources/:sourceID/assets",
	"POST /me/sources/:sourceID/assets/:assetID/supersede",
	"POST /me/sources/:sourceID/extractions",
	"GET /me/sources/:sourceID/extractions",
	"GET /me/extractions/:extractionID",
	"POST /me/extractions/:extractionID/process",
	"POST /me/extractions/:extractionID/analyses",
	"GET /me/extractions/:extractionID/analyses",
	"GET /me/analyses/:analysisID",
	"POST /me/analyses/:analysisID/process",
}

// AuthorSourceRoutes returns a copy of the authenticated source route list.
func AuthorSourceRoutes() []string {
	out := make([]string, len(authorSourceRoutes))
	copy(out, authorSourceRoutes)
	return out
}

// registerRoutes connects URL paths to handlers.
//
// Health, readiness and the public catalog routes need no authentication and
// are always registered. The author routes under /me always require
// authentication and are registered in every environment.
func (s *Server) registerRoutes(deps Dependencies) error {
	s.app.Get("/health", NewHealthHandler(deps.Health).Check)
	s.app.Get("/ready", NewReadyHandler(deps.Readiness).Ready)

	// Public catalog routes: published courses and published lessons only,
	// no authentication.
	public := deps.PublicCourses
	s.app.Get("/public/courses", public.List)
	s.app.Get("/public/courses/:courseID", public.Get)
	publicLessons := deps.PublicLessons
	s.app.Get("/public/courses/:courseID/chapters/:chapterID/lessons", publicLessons.ListPublishedByChapter)
	s.app.Get("/public/lessons/:lessonID", publicLessons.GetPublished)

	// Authenticated author routes: every route requires a Bearer token and
	// owner-checked use cases.
	author := s.app.Group("/me", authenticate(deps.Authenticator))
	h := deps.Courses
	l := deps.Lessons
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

	author.Post("/courses/:courseID/chapters/:chapterID/lessons", l.Create)
	author.Get("/courses/:courseID/chapters/:chapterID/lessons", l.ListByChapter)
	author.Get("/lessons/:lessonID", l.Get)
	author.Patch("/lessons/:lessonID/versions/:versionNumber/content", l.UpdateDraftContent)
	author.Post("/lessons/:lessonID/versions/:versionNumber/objectives", l.AddObjective)
	author.Patch("/lessons/:lessonID/versions/:versionNumber/objectives/:objectiveID", l.UpdateObjective)
	author.Delete("/lessons/:lessonID/versions/:versionNumber/objectives/:objectiveID", l.RemoveObjective)
	author.Post("/lessons/:lessonID/versions/:versionNumber/sections", l.AddSection)
	author.Patch("/lessons/:lessonID/versions/:versionNumber/sections/:sectionID", l.RenameSection)
	author.Post("/lessons/:lessonID/versions/:versionNumber/sections/:sectionID/move", l.MoveSection)
	author.Delete("/lessons/:lessonID/versions/:versionNumber/sections/:sectionID", l.RemoveSection)
	author.Post("/lessons/:lessonID/versions/:versionNumber/sections/:sectionID/blocks", l.AddBlock)
	author.Patch("/lessons/:lessonID/versions/:versionNumber/sections/:sectionID/blocks/:blockID", l.UpdateBlock)
	author.Post("/lessons/:lessonID/versions/:versionNumber/sections/:sectionID/blocks/:blockID/move", l.MoveBlock)
	author.Delete("/lessons/:lessonID/versions/:versionNumber/sections/:sectionID/blocks/:blockID", l.RemoveBlock)
	author.Post("/lessons/:lessonID/versions/:versionNumber/submit", l.SubmitForReview)
	author.Post("/lessons/:lessonID/versions/:versionNumber/approve", l.Approve)
	author.Post("/lessons/:lessonID/versions/:versionNumber/reject", l.Reject)
	author.Post("/lessons/:lessonID/versions/:versionNumber/return-to-draft", l.ReturnToDraft)
	author.Post("/lessons/:lessonID/versions/:versionNumber/publish", l.Publish)
	author.Post("/lessons/:lessonID/drafts", l.CreateDraft)

	sources := deps.Sources
	author.Post("/sources", sources.Register)
	author.Get("/sources", sources.List)
	author.Get("/sources/:sourceID", sources.Get)
	author.Patch("/sources/:sourceID", sources.Update)
	author.Post("/sources/:sourceID/archive", sources.Archive)
	author.Post("/sources/:sourceID/assets", sources.AddAsset)
	author.Post("/sources/:sourceID/assets/:assetID/supersede", sources.SupersedeAsset)

	extractions := deps.Extractions
	author.Post("/sources/:sourceID/extractions", extractions.Start)
	author.Get("/sources/:sourceID/extractions", extractions.List)
	author.Get("/extractions/:extractionID", extractions.Get)
	author.Post("/extractions/:extractionID/process", extractions.Process)

	analyses := deps.Analyses
	author.Post("/extractions/:extractionID/analyses", analyses.Start)
	author.Get("/extractions/:extractionID/analyses", analyses.List)
	author.Get("/analyses/:analysisID", analyses.Get)
	author.Post("/analyses/:analysisID/process", analyses.Process)

	s.app.Use(func(c fiber.Ctx) error {
		return fiber.ErrNotFound
	})
	return nil
}
