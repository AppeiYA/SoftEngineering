package course

import (
	"context"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// GetCourse returns one course with its chapters.
type GetCourse struct {
	repo outbound.CourseRepository
}

var _ inbound.CourseGetter = (*GetCourse)(nil)

// NewGetCourse builds the use case.
func NewGetCourse(repo outbound.CourseRepository) *GetCourse {
	return &GetCourse{repo: repo}
}

// Get loads the aggregate and maps it to the detail view.
func (u *GetCourse) Get(ctx context.Context, in inbound.GetCourseInput) (inbound.CourseDetailView, error) {
	stored, err := loadCourse(ctx, u.repo, in.CourseID)
	if err != nil {
		return inbound.CourseDetailView{}, err
	}
	return detailView(stored.Course, stored.Version), nil
}
