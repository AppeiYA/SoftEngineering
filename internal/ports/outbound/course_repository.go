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

// CourseFilter selects one page of courses.
type CourseFilter struct {
	Limit  int
	Offset int
}

// CourseRepository stores and loads whole Course aggregates.
//
// Course is the aggregate root, so this is the only repository for courses
// and their chapters. There is no chapter repository: a chapter is stored and
// loaded only as part of its course.
//
// Create inserts a new course with version 1. Update replaces an existing
// course and all of its chapters, but only when the stored version still
// equals the version in the given StoredCourse. Both write the whole aggregate
// in one transaction.
type CourseRepository interface {
	Create(ctx context.Context, c *course.Course) error
	Update(ctx context.Context, stored StoredCourse) error
	FindByID(ctx context.Context, id course.ID) (StoredCourse, error)
	List(ctx context.Context, filter CourseFilter) (items []*course.Course, total int, err error)
}
