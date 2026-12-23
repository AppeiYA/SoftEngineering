package course

import (
	"context"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

const (
	defaultPage     = 1
	defaultPageSize = 20
	maxPageSize     = 100
)

// ListCourses returns one page of courses.
type ListCourses struct {
	repo outbound.CourseRepository
}

var _ inbound.CourseLister = (*ListCourses)(nil)

// NewListCourses builds the use case.
func NewListCourses(repo outbound.CourseRepository) *ListCourses {
	return &ListCourses{repo: repo}
}

// List applies the paging defaults in the application layer, loads one page
// and maps it to list items.
func (u *ListCourses) List(ctx context.Context, in inbound.ListCoursesInput) (inbound.CourseList, error) {
	if err := authorizeAuthor(in.Actor); err != nil {
		return inbound.CourseList{}, err
	}

	page := in.Page
	if page < 1 {
		page = defaultPage
	}

	pageSize := in.PageSize
	if pageSize < 1 {
		pageSize = defaultPageSize
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}

	// The owner scope comes from the verified identity, never from the request.
	filter := outbound.CourseFilter{
		OwnerID: in.Actor.UserID,
		Limit:   pageSize,
		Offset:  (page - 1) * pageSize,
	}

	stored, total, err := u.repo.List(ctx, filter)
	if err != nil {
		return inbound.CourseList{}, customerrors.Wrap(err, customerrors.KindInternal, "course_list_failed", "courses could not be listed")
	}

	items := make([]inbound.CourseListItem, 0, len(stored))
	for _, s := range stored {
		items = append(items, listItem(s.Course, s.Version))
	}

	return inbound.CourseList{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}
