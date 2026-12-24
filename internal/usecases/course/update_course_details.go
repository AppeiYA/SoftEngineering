package course

import (
	"context"
	"time"

	domaincourse "github.com/seplatform/backend/internal/domain/course"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

// UpdateCourseDetails changes the title and the summary of a course.
type UpdateCourseDetails struct {
	repo  outbound.CourseRepository
	clock func() time.Time
}

var _ inbound.CourseDetailsUpdater = (*UpdateCourseDetails)(nil)

// NewUpdateCourseDetails builds the use case. Both dependencies are injected
// and neither may be nil.
func NewUpdateCourseDetails(repo outbound.CourseRepository, clock func() time.Time) *UpdateCourseDetails {
	return &UpdateCourseDetails{repo: repo, clock: clock}
}

// UpdateDetails changes only the fields that the caller sends. An empty
// request is rejected, so a call always changes something.
func (u *UpdateCourseDetails) UpdateDetails(ctx context.Context, in inbound.UpdateCourseDetailsInput) (inbound.CourseDetailView, error) {
	if err := authorizeAuthor(in.Actor); err != nil {
		return inbound.CourseDetailView{}, err
	}
	if in.Title == nil && in.Summary == nil {
		return inbound.CourseDetailView{}, customerrors.Invalid("course_update_empty", "send a title, a summary, or both")
	}

	// Validate the new values before the load, so bad input fails fast.
	var title domaincourse.Title
	if in.Title != nil {
		parsed, err := domaincourse.NewTitle(*in.Title)
		if err != nil {
			return inbound.CourseDetailView{}, err
		}
		title = parsed
	}

	var summary domaincourse.Summary
	if in.Summary != nil {
		parsed, err := domaincourse.NewSummary(*in.Summary)
		if err != nil {
			return inbound.CourseDetailView{}, err
		}
		summary = parsed
	}

	stored, err := loadOwnedCourse(ctx, u.repo, in.CourseID, in.Actor)
	if err != nil {
		return inbound.CourseDetailView{}, err
	}
	if err := checkExpectedVersion(stored, in.ExpectedVersion); err != nil {
		return inbound.CourseDetailView{}, err
	}
	c := stored.Course

	now := changeTime(u.clock)
	if in.Title != nil {
		if err := c.Rename(title, now); err != nil {
			return inbound.CourseDetailView{}, err
		}
	}
	if in.Summary != nil {
		if err := c.ChangeSummary(summary, now); err != nil {
			return inbound.CourseDetailView{}, err
		}
	}

	if err := saveCourse(ctx, u.repo, stored); err != nil {
		return inbound.CourseDetailView{}, err
	}
	return detailView(c, stored.Version+1), nil
}
