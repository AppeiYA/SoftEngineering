package course

import (
	"context"
	"time"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// UnpublishCourse returns one course to draft.
type UnpublishCourse struct {
	repo  outbound.CourseRepository
	clock func() time.Time
}

var _ inbound.CourseUnpublisher = (*UnpublishCourse)(nil)

// NewUnpublishCourse builds the use case. No dependency may be nil.
func NewUnpublishCourse(repo outbound.CourseRepository, clock func() time.Time) *UnpublishCourse {
	return &UnpublishCourse{repo: repo, clock: clock}
}

// Unpublish returns the course to draft and stores it. The chapters keep
// their state.
func (u *UnpublishCourse) Unpublish(ctx context.Context, in inbound.UnpublishCourseInput) (inbound.CourseDetailView, error) {
	if err := authorizeAuthor(in.Actor); err != nil {
		return inbound.CourseDetailView{}, err
	}
	stored, err := loadOwnedCourse(ctx, u.repo, in.CourseID, in.Actor)
	if err != nil {
		return inbound.CourseDetailView{}, err
	}
	if err := checkExpectedVersion(stored, in.ExpectedVersion); err != nil {
		return inbound.CourseDetailView{}, err
	}
	c := stored.Course

	if err := c.Unpublish(changeTime(u.clock)); err != nil {
		return inbound.CourseDetailView{}, err
	}

	if err := saveCourse(ctx, u.repo, stored); err != nil {
		return inbound.CourseDetailView{}, err
	}
	return detailView(c, stored.Version+1), nil
}
