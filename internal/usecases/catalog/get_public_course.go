package catalog

import (
	"context"
	"errors"

	domaincourse "github.com/seplatform/backend/internal/domain/course"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

// GetPublicCourse returns one published course with its chapters.
type GetPublicCourse struct {
	reader outbound.PublishedCourseReader
}

var _ inbound.PublicCourseGetter = (*GetPublicCourse)(nil)

// NewGetPublicCourse builds the use case.
func NewGetPublicCourse(reader outbound.PublishedCourseReader) *GetPublicCourse {
	return &GetPublicCourse{reader: reader}
}

// Get loads one published course. A draft, a missing course and a non-course
// ID value that parses as an ID all become the same public not-found error,
// so a public caller cannot tell a draft from a missing course.
func (u *GetPublicCourse) Get(ctx context.Context, in inbound.GetPublicCourseInput) (inbound.PublicCourseDetailView, error) {
	id, err := domaincourse.NewID(in.CourseID)
	if err != nil {
		return inbound.PublicCourseDetailView{}, err
	}

	stored, err := u.reader.FindPublishedByID(ctx, id)
	if err != nil {
		if errors.Is(err, outbound.ErrCourseNotFound) {
			return inbound.PublicCourseDetailView{}, customerrors.NotFound("course_not_found", "course was not found")
		}
		return inbound.PublicCourseDetailView{}, customerrors.Wrap(err, customerrors.KindInternal, "course_load_failed", "course could not be loaded")
	}
	if stored.Course == nil || !stored.Course.IsPublished() {
		return inbound.PublicCourseDetailView{}, customerrors.NotFound("course_not_found", "course was not found")
	}

	return publicDetailView(stored.Course), nil
}
