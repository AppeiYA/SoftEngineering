package outbound

import (
	"context"
	"errors"

	"github.com/seplatform/backend/internal/domain/lesson"
)

// ErrLessonNotFound says that a lesson does not exist. Repository adapters
// return it from FindByID and Update; use cases turn it into a public
// customerrors.NotFound error.
var ErrLessonNotFound = errors.New("lesson not found")

// ErrLessonConflict says that the stored lesson changed after it was loaded,
// so the write was refused. Repository adapters return it from Update; use
// cases turn it into a public customerrors.Conflict error.
var ErrLessonConflict = errors.New("lesson was changed by another writer")

// StoredLesson is a loaded lesson together with the version it was read at.
//
// The version is a persistence concern, so it stays outside the domain: the
// aggregate holds no version field. Load the pair with FindByID, change the
// aggregate through its domain methods, and give the same pair back to Update.
//
// CourseID is the course of the parent chapter. Use cases load that course to
// check ownership. It is empty for an unknown course.
type StoredLesson struct {
	Lesson   *lesson.Lesson
	Version  int64
	CourseID string
}

// LessonFilter selects one page of lessons.
type LessonFilter struct {
	Limit  int
	Offset int
}

// LessonRepository stores and loads whole Lesson aggregates.
//
// Lesson is the aggregate root, so this is the only repository for lessons and
// their versions, sections, learning objectives and content blocks. There are
// no child repositories: nested records are stored and loaded only as part of
// their lesson.
//
// Create inserts a new lesson with version 1. Update replaces an existing
// lesson and all of its nested records, but only when the stored version still
// equals the version in the given StoredLesson. Both write the whole aggregate
// in one transaction.
type LessonRepository interface {
	Create(ctx context.Context, l *lesson.Lesson) error
	Update(ctx context.Context, stored StoredLesson) error
	FindByID(ctx context.Context, id lesson.ID) (StoredLesson, error)
	ListByChapter(ctx context.Context, chapterID lesson.ChapterID, filter LessonFilter) (items []*lesson.Lesson, total int, err error)
	// ListByCourseChapter returns one page of lessons of a chapter inside one
	// course, ordered by position, with the stored aggregate version. It
	// scopes by course as well as chapter, so a chapter ID shared by two
	// courses cannot leak lessons across courses.
	ListByCourseChapter(ctx context.Context, courseID string, chapterID lesson.ChapterID, filter LessonFilter) (items []StoredLesson, total int, err error)
}
