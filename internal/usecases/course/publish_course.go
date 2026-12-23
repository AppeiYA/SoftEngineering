package course

import (
	"context"
	"time"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// PublishCourse publishes one course.
type PublishCourse struct {
	repo  outbound.CourseRepository
	clock func() time.Time
}

var _ inbound.CoursePublisher = (*PublishCourse)(nil)

// NewPublishCourse builds the use case. No dependency may be nil.
func NewPublishCourse(repo outbound.CourseRepository, clock func() time.Time) *PublishCourse {
	return &PublishCourse{repo: repo, clock: clock}
}

// Publish lets the course check that it has published chapters, then stores
// it.
func (u *PublishCourse) Publish(ctx context.Context, in inbound.PublishCourseInput) (inbound.CourseDetailView, error) {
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

	if err := c.Publish(changeTime(u.clock)); err != nil {
		return inbound.CourseDetailView{}, err
	}

	if err := saveCourse(ctx, u.repo, stored); err != nil {
		return inbound.CourseDetailView{}, err
	}
	return detailView(c, stored.Version+1), nil
}
