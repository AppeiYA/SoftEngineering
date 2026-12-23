package outbound

import (
	"context"

	"github.com/seplatform/backend/internal/domain/lesson"
)

// PublishedLessonReader reads lessons for public callers.
//
// Draft visibility is a property of this port, not a parameter: the adapter
// returns only lessons that have a current published version in a published
// chapter of a published course, and it returns ErrLessonNotFound for a
// missing lesson and for an unpublished lesson alike.
type PublishedLessonReader interface {
	ListPublishedByChapter(ctx context.Context, courseID string, chapterID lesson.ChapterID, filter LessonFilter) (items []StoredLesson, total int, err error)
	FindPublishedByID(ctx context.Context, id lesson.ID) (StoredLesson, error)
}
