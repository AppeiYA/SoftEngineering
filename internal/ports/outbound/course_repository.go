package outbound

import (
	"context"
	"errors"

	"github.com/seplatform/backend/internal/domain/course"
)

// ErrCourseNotFound says that a course does not exist. Repository adapters
// return it from FindByID and Update; use cases turn it into a public
// customerrors.NotFound error.
var ErrCourseNotFound = errors.New("course not found")

// ErrCourseConflict says that the stored course changed after it was loaded,
// so the write was refused. Repository adapters return it from Update; use
// cases turn it into a public customerrors.Conflict error.
var ErrCourseConflict = errors.New("course was changed by another writer")

// ErrChapterHasLessons says that a chapter cannot be removed because lessons
// still reference it in storage. Repository adapters return it from Update
// when a removed chapter is still in use; use cases turn it into a public
// customerrors.Conflict error. The domain stays free of lesson knowledge.
var ErrChapterHasLessons = errors.New("chapter still has lessons")

// StoredCourse is a loaded course together with the version it was read at.
//
// The version is a persistence concern, so it stays outside the domain: the
// aggregate holds no version field. Load the pair with FindByID, change the
// aggregate through its domain methods, and give the same pair back to Update.
// The adapter increments the stored version only when the guarded update
// matches, so a stale pair is refused instead of overwriting a newer write.
type StoredCourse struct {
	Course  *course.Course
	Version int64
}

// CourseFilter selects one page of courses on the author path.
//
// OwnerID is the internal user ID of the author. The author list always sets
// it from the verified identity, and the adapter refuses an empty owner, so
// an author read can never return the courses of another author. The public
// read port uses this type for paging only; it ignores OwnerID and filters on
// the published status in its own adapter.
type CourseFilter struct {
	OwnerID string
	Limit   int
	Offset  int
}

// CourseRepository stores and loads whole Course aggregates.
//
// Course is the aggregate root, so this is the only repository for courses
// and their chapters. There is no chapter repository: a chapter is stored and
// loaded only as part of its course.
//
// Create inserts a new course with version 1. Update saves an existing course
// and reconciles its chapters by ID, but only when the stored version still
// equals the version in the given StoredCourse. A removed chapter that still
// has lessons is refused with ErrChapterHasLessons. Both write the whole
// aggregate in one transaction.
//
// List returns each course with the version it was read at, so clients can
// see the version and send it back on a later mutation.
type CourseRepository interface {
	Create(ctx context.Context, c *course.Course) error
	Update(ctx context.Context, stored StoredCourse) error
	FindByID(ctx context.Context, id course.ID) (StoredCourse, error)
	List(ctx context.Context, filter CourseFilter) (items []StoredCourse, total int, err error)
}
