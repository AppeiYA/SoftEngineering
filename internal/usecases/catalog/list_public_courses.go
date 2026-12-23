package catalog

import (
	"context"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

// ListPublicCourses returns one page of published courses.
type ListPublicCourses struct {
	reader outbound.PublishedCourseReader
}

var _ inbound.PublicCourseLister = (*ListPublicCourses)(nil)

// NewListPublicCourses builds the use case.
func NewListPublicCourses(reader outbound.PublishedCourseReader) *ListPublicCourses {
	return &ListPublicCourses{reader: reader}
}

// List applies the paging defaults, reads one page of published courses and
// maps it to public list items. A course that is not published is skipped as
// a second line of defence, even though the reader must not return one.
func (u *ListPublicCourses) List(ctx context.Context, in inbound.ListPublicCoursesInput) (inbound.PublicCourseList, error) {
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

	filter := outbound.CourseFilter{
		Limit:  pageSize,
		Offset: (page - 1) * pageSize,
	}

	stored, total, err := u.reader.ListPublished(ctx, filter)
	if err != nil {
		return inbound.PublicCourseList{}, customerrors.Wrap(err, customerrors.KindInternal, "course_list_failed", "courses could not be listed")
	}

	items := make([]inbound.PublicCourseListItem, 0, len(stored))
	for _, s := range stored {
		if s.Course == nil || !s.Course.IsPublished() {
			continue
		}
		items = append(items, publicListItem(s.Course))
	}

	return inbound.PublicCourseList{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}
