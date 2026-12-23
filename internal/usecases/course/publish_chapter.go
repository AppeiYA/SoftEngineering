package course

import (
	"context"
	"time"

	"github.com/seplatform/backend/internal/domain/chapter"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// PublishChapter publishes one chapter.
type PublishChapter struct {
	repo  outbound.CourseRepository
	clock func() time.Time
}

var _ inbound.ChapterPublisher = (*PublishChapter)(nil)

// NewPublishChapter builds the use case. No dependency may be nil.
func NewPublishChapter(repo outbound.CourseRepository, clock func() time.Time) *PublishChapter {
	return &PublishChapter{repo: repo, clock: clock}
}

// PublishChapter publishes the chapter through the course. A chapter may be
// published while the course is a draft.
func (u *PublishChapter) PublishChapter(ctx context.Context, in inbound.PublishChapterInput) (inbound.CourseDetailView, error) {
	if err := authorizeAuthor(in.Actor); err != nil {
		return inbound.CourseDetailView{}, err
	}
	chapterID, err := chapter.NewID(in.ChapterID)
	if err != nil {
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

	if err := c.PublishChapter(chapterID, changeTime(u.clock)); err != nil {
		return inbound.CourseDetailView{}, err
	}

	if err := saveCourse(ctx, u.repo, stored); err != nil {
		return inbound.CourseDetailView{}, err
	}
	return detailView(c, stored.Version+1), nil
}
