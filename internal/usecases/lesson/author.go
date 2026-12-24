// Package lesson holds the application operations for lessons on the author
// path and the public reader path.
//
// Author operations check the author role and course ownership. They load a
// lesson with its stored aggregate version, apply one domain operation and
// save the same pair, which refuses the write if another writer saved first.
// The aggregate version guards the lesson row; the content version number
// selects the version inside the aggregate. The version never enters the
// domain.
//
// Public operations read only through the PublishedLessonReader port, which
// returns published lessons and nothing else. They return the current
// published version only.
package lesson

import (
	"context"
	"errors"
	"time"

	domaincourse "github.com/seplatform/backend/internal/domain/course"
	domainlesson "github.com/seplatform/backend/internal/domain/lesson"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

const (
	defaultPage     = 1
	defaultPageSize = 20
	maxPageSize     = 100
)

// Author holds the author lesson operations.
type Author struct {
	lessons outbound.LessonRepository
	courses outbound.CourseRepository
	ids     outbound.IDGenerator
	clock   func() time.Time
}

var _ inbound.LessonAuthor = (*Author)(nil)

// NewAuthor builds the author lesson service. No dependency may be nil.
func NewAuthor(lessons outbound.LessonRepository, courses outbound.CourseRepository, ids outbound.IDGenerator, clock func() time.Time) *Author {
	return &Author{lessons: lessons, courses: courses, ids: ids, clock: clock}
}

func changeTime(clock func() time.Time) time.Time {
	return clock().UTC()
}

// authorizeAuthor refuses a caller that is not an authenticated author.
func authorizeAuthor(actor inbound.Identity) error {
	if actor.UserID == "" {
		return customerrors.Unauthorized("authentication_required", "authentication is required")
	}
	if !actor.HasRole(inbound.RoleAuthor) {
		return customerrors.Forbidden("author_role_required", "the author role is required")
	}
	return nil
}

// loadOwnedCourse loads a course and checks that the caller owns it. A
// missing course, an unowned legacy row and a course of another author all
// become course_not_found.
func (a *Author) loadOwnedCourse(ctx context.Context, rawID string, actor inbound.Identity) (outbound.StoredCourse, error) {
	id, err := domaincourse.NewID(rawID)
	if err != nil {
		return outbound.StoredCourse{}, err
	}
	stored, err := a.courses.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, outbound.ErrCourseNotFound) {
			return outbound.StoredCourse{}, customerrors.NotFound("course_not_found", "course was not found")
		}
		return outbound.StoredCourse{}, customerrors.Wrap(err, customerrors.KindInternal, "course_load_failed", "course could not be loaded")
	}
	if stored.Course == nil || !stored.Course.IsOwnedBy(actor.UserID) {
		return outbound.StoredCourse{}, customerrors.NotFound("course_not_found", "course was not found")
	}
	return stored, nil
}

func courseHasChapter(c *domaincourse.Course, chapterID string) bool {
	for _, ch := range c.Chapters() {
		if ch.ID().String() == chapterID {
			return true
		}
	}
	return false
}

// loadOwnedLesson loads a lesson and checks that its course belongs to the
// caller. A missing lesson and a lesson of another author both become
// lesson_not_found, so a caller cannot tell them apart.
func (a *Author) loadOwnedLesson(ctx context.Context, actor inbound.Identity, rawLessonID string) (outbound.StoredLesson, error) {
	if err := authorizeAuthor(actor); err != nil {
		return outbound.StoredLesson{}, err
	}
	id, err := domainlesson.NewID(rawLessonID)
	if err != nil {
		return outbound.StoredLesson{}, err
	}
	stored, err := a.lessons.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, outbound.ErrLessonNotFound) {
			return outbound.StoredLesson{}, customerrors.NotFound("lesson_not_found", "lesson was not found")
		}
		return outbound.StoredLesson{}, customerrors.Wrap(err, customerrors.KindInternal, "lesson_load_failed", "lesson could not be loaded")
	}
	if stored.Lesson == nil {
		return outbound.StoredLesson{}, customerrors.NotFound("lesson_not_found", "lesson was not found")
	}
	if _, err := a.loadOwnedCourse(ctx, stored.CourseID, actor); err != nil {
		if customerrors.KindOf(err) == customerrors.KindNotFound {
			return outbound.StoredLesson{}, customerrors.NotFound("lesson_not_found", "lesson was not found")
		}
		return outbound.StoredLesson{}, err
	}
	return stored, nil
}

// checkExpectedVersion refuses a missing or stale client aggregate version.
func checkExpectedVersion(stored outbound.StoredLesson, expected int64) error {
	if expected < 1 {
		return customerrors.Invalid("version_required", "expected version is required")
	}
	if stored.Version != expected {
		return customerrors.Conflict("lesson_conflict", "lesson changed since it was loaded; load it again")
	}
	return nil
}

// save stores a changed lesson with the version it was loaded at.
func (a *Author) save(ctx context.Context, stored outbound.StoredLesson) error {
	if err := a.lessons.Update(ctx, stored); err != nil {
		if errors.Is(err, outbound.ErrLessonConflict) {
			return customerrors.Conflict("lesson_conflict", "lesson changed since it was loaded; load it again")
		}
		if errors.Is(err, outbound.ErrLessonNotFound) {
			return customerrors.NotFound("lesson_not_found", "lesson was not found")
		}
		return customerrors.Wrap(err, customerrors.KindInternal, "lesson_update_failed", "lesson could not be updated")
	}
	return nil
}

func targetVersion(n int) (domainlesson.VersionNumber, error) {
	return domainlesson.NewVersionNumber(n)
}

// Create creates a draft lesson at the end of a chapter of an owned course.
func (a *Author) Create(ctx context.Context, in inbound.CreateLessonInput) (inbound.LessonDetailView, error) {
	if err := authorizeAuthor(in.Actor); err != nil {
		return inbound.LessonDetailView{}, err
	}

	chapterID, err := domainlesson.NewChapterID(in.ChapterID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	title, err := domainlesson.NewVersionTitle(in.Title)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	introduction, err := domainlesson.NewIntroduction(in.Introduction)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}

	storedCourse, err := a.loadOwnedCourse(ctx, in.CourseID, in.Actor)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if !courseHasChapter(storedCourse.Course, chapterID.String()) {
		return inbound.LessonDetailView{}, customerrors.NotFound("chapter_not_found", "chapter was not found in this course")
	}

	_, total, err := a.lessons.ListByCourseChapter(ctx, storedCourse.Course.ID().String(), chapterID, outbound.LessonFilter{Limit: 1})
	if err != nil {
		return inbound.LessonDetailView{}, customerrors.Wrap(err, customerrors.KindInternal, "lesson_create_failed", "lesson could not be created")
	}
	position, err := domainlesson.NewPosition(total + 1)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}

	rawID, err := a.ids.NewID(ctx)
	if err != nil {
		return inbound.LessonDetailView{}, customerrors.Wrap(err, customerrors.KindInternal, "lesson_id_generation_failed", "lesson id could not be made")
	}
	id, err := domainlesson.NewID(rawID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}

	l, err := domainlesson.NewLesson(id, chapterID, position, title, introduction, changeTime(a.clock))
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := a.lessons.Create(ctx, l); err != nil {
		return inbound.LessonDetailView{}, customerrors.Wrap(err, customerrors.KindInternal, "lesson_create_failed", "lesson could not be created")
	}

	return detailView(outbound.StoredLesson{Lesson: l, Version: 1, CourseID: storedCourse.Course.ID().String()}), nil
}

// Get returns one lesson on the author path with its full version history.
func (a *Author) Get(ctx context.Context, in inbound.GetLessonInput) (inbound.LessonDetailView, error) {
	stored, err := a.loadOwnedLesson(ctx, in.Actor, in.LessonID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	return detailView(stored), nil
}

// ListByChapter returns one page of lessons of a chapter on the author path.
func (a *Author) ListByChapter(ctx context.Context, in inbound.ListLessonsByChapterInput) (inbound.LessonList, error) {
	if err := authorizeAuthor(in.Actor); err != nil {
		return inbound.LessonList{}, err
	}

	chapterID, err := domainlesson.NewChapterID(in.ChapterID)
	if err != nil {
		return inbound.LessonList{}, err
	}
	storedCourse, err := a.loadOwnedCourse(ctx, in.CourseID, in.Actor)
	if err != nil {
		return inbound.LessonList{}, err
	}
	if !courseHasChapter(storedCourse.Course, chapterID.String()) {
		return inbound.LessonList{}, customerrors.NotFound("chapter_not_found", "chapter was not found in this course")
	}

	page, pageSize := paging(in.Page, in.PageSize)
	items, total, err := a.lessons.ListByCourseChapter(
		ctx,
		storedCourse.Course.ID().String(),
		chapterID,
		outbound.LessonFilter{Limit: pageSize, Offset: (page - 1) * pageSize},
	)
	if err != nil {
		return inbound.LessonList{}, customerrors.Wrap(err, customerrors.KindInternal, "lesson_list_failed", "lessons could not be listed")
	}

	out := make([]inbound.LessonListItem, 0, len(items))
	for _, stored := range items {
		out = append(out, listItem(stored))
	}
	return inbound.LessonList{Items: out, Total: total, Page: page, PageSize: pageSize}, nil
}

func paging(page, pageSize int) (int, int) {
	if page < 1 {
		page = defaultPage
	}
	if pageSize < 1 {
		pageSize = defaultPageSize
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}
	return page, pageSize
}
