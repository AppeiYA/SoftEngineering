// Package course holds the application operations for courses and their
// chapters.
//
// Course is the aggregate root. Every chapter operation loads a course, calls
// a course method and stores the course again, so there is no chapter
// repository and no separate chapter service.
//
// A loaded course comes back from the repository with the version it was read
// at. The use cases pass that same pair to the repository on save, which
// refuses the write if another writer got there first. The version never
// enters the domain.
//
// The package depends on the domain, on the inbound port models and on the
// outbound port interfaces. It imports no HTTP, framework or database
// package, and it holds no JSON or database tag.
package course

import (
	"context"
	"errors"
	"time"

	"github.com/seplatform/backend/internal/domain/chapter"
	domaincourse "github.com/seplatform/backend/internal/domain/course"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

// loadCourse parses a course ID and loads the aggregate with its stored
// version. A missing course becomes a public not-found error. Any other
// repository error keeps its cause and becomes an internal error, so the
// adapter failure stays visible in the log.
func loadCourse(ctx context.Context, repo outbound.CourseRepository, rawID string) (outbound.StoredCourse, error) {
	id, err := domaincourse.NewID(rawID)
	if err != nil {
		return outbound.StoredCourse{}, err
	}

	stored, err := repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, outbound.ErrCourseNotFound) {
			return outbound.StoredCourse{}, customerrors.NotFound("course_not_found", "course was not found")
		}
		return outbound.StoredCourse{}, customerrors.Wrap(err, customerrors.KindInternal, "course_load_failed", "course could not be loaded")
	}
	if stored.Course == nil {
		return outbound.StoredCourse{}, customerrors.NotFound("course_not_found", "course was not found")
	}
	return stored, nil
}

// authorizeAuthor refuses a caller that is not an authenticated author. The
// author role is required for the author management path (/me/courses).
func authorizeAuthor(actor inbound.Identity) error {
	if actor.UserID == "" {
		return customerrors.Unauthorized("authentication_required", "authentication is required")
	}
	if !actor.HasRole(inbound.RoleAuthor) {
		return customerrors.Forbidden("author_role_required", "the author role is required")
	}
	return nil
}

// authorizeOwner refuses a caller that does not own the course. A course of
// another author is reported as not found, so the caller cannot tell it from
// a missing course.
func authorizeOwner(c *domaincourse.Course, actor inbound.Identity) error {
	if c == nil || !c.IsOwnedBy(actor.UserID) {
		return customerrors.NotFound("course_not_found", "course was not found")
	}
	return nil
}

// loadOwnedCourse loads a course and checks that the caller owns it. A
// missing course, an unowned legacy row and a course of another author all
// become the same public not-found error.
func loadOwnedCourse(ctx context.Context, repo outbound.CourseRepository, rawID string, actor inbound.Identity) (outbound.StoredCourse, error) {
	stored, err := loadCourse(ctx, repo, rawID)
	if err != nil {
		return outbound.StoredCourse{}, err
	}
	if err := authorizeOwner(stored.Course, actor); err != nil {
		return outbound.StoredCourse{}, err
	}
	return stored, nil
}

// saveCourse stores a changed course together with the version it was loaded
// at. A stale version means another writer saved the course first, so the
// change is refused with a public conflict error. A removed chapter that
// still has lessons is refused with a public conflict error too. Other
// failures become an internal error with the cause kept.
func saveCourse(ctx context.Context, repo outbound.CourseRepository, stored outbound.StoredCourse) error {
	if err := repo.Update(ctx, stored); err != nil {
		if errors.Is(err, outbound.ErrCourseConflict) {
			return customerrors.Conflict("course_conflict", "course changed since it was loaded; load it again")
		}
		if errors.Is(err, outbound.ErrChapterHasLessons) {
			return customerrors.Conflict("chapter_has_lessons", "chapter still has lessons and cannot be removed")
		}
		return customerrors.Wrap(err, customerrors.KindInternal, "course_update_failed", "course could not be updated")
	}
	return nil
}

// checkExpectedVersion refuses a missing or stale client version. A missing
// value means the client did not send the version it read. A different value
// means another writer saved the course after the client read it. The check
// runs against the version loaded in this request; the repository guard still
// closes the race between this load and the save.
func checkExpectedVersion(stored outbound.StoredCourse, expected int64) error {
	if expected < 1 {
		return customerrors.Invalid("version_required", "expected version is required")
	}
	if stored.Version != expected {
		return customerrors.Conflict("course_conflict", "course changed since it was loaded; load it again")
	}
	return nil
}

// changeTime returns the injected clock value. Each call is one change.
func changeTime(clock func() time.Time) time.Time {
	return clock().UTC()
}

func detailView(c *domaincourse.Course, version int64) inbound.CourseDetailView {
	chapters := c.Chapters()
	views := make([]inbound.ChapterView, 0, len(chapters))
	for _, ch := range chapters {
		views = append(views, chapterView(ch))
	}

	return inbound.CourseDetailView{
		ID:        c.ID().String(),
		Title:     c.Title().String(),
		Summary:   c.Summary().String(),
		Status:    string(c.Status()),
		Version:   version,
		Chapters:  views,
		CreatedAt: c.CreatedAt(),
		UpdatedAt: c.UpdatedAt(),
	}
}

func chapterView(ch chapter.Chapter) inbound.ChapterView {
	return inbound.ChapterView{
		ID:        ch.ID().String(),
		Title:     ch.Title().String(),
		Position:  ch.Position().Int(),
		Status:    string(ch.Status()),
		CreatedAt: ch.CreatedAt(),
		UpdatedAt: ch.UpdatedAt(),
	}
}

func listItem(c *domaincourse.Course, version int64) inbound.CourseListItem {
	return inbound.CourseListItem{
		ID:           c.ID().String(),
		Title:        c.Title().String(),
		Summary:      c.Summary().String(),
		Status:       string(c.Status()),
		Version:      version,
		ChapterCount: c.ChapterCount(),
		CreatedAt:    c.CreatedAt(),
		UpdatedAt:    c.UpdatedAt(),
	}
}
