package outbound

import (
	"context"

	"github.com/seplatform/backend/internal/domain/course"
)

// PublishedCourseReader reads courses for public callers.
//
// Draft visibility is a property of this port, not a parameter: the adapter
// only returns courses whose status is published, and it returns
// ErrCourseNotFound for a missing course and for a draft course alike. A
// public caller therefore cannot ask for drafts and cannot tell a draft from
// a missing course.
type PublishedCourseReader interface {
	ListPublished(ctx context.Context, filter CourseFilter) (items []StoredCourse, total int, err error)
	FindPublishedByID(ctx context.Context, id course.ID) (StoredCourse, error)
}
