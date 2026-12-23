package course

import (
	"context"
	"time"

	"github.com/seplatform/backend/internal/domain/chapter"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// UnpublishChapter returns one chapter to draft.
type UnpublishChapter struct {
	repo  outbound.CourseRepository
	clock func() time.Time
}

var _ inbound.ChapterUnpublisher = (*UnpublishChapter)(nil)

// NewUnpublishChapter builds the use case. No dependency may be nil.
func NewUnpublishChapter(repo outbound.CourseRepository, clock func() time.Time) *UnpublishChapter {
	return &UnpublishChapter{repo: repo, clock: clock}
}

// UnpublishChapter unpublishes the chapter through the course. The course
// rejects the change while the course itself is published.
func (u *UnpublishChapter) UnpublishChapter(ctx context.Context, in inbound.UnpublishChapterInput) (inbound.CourseDetailView, error) {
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

	if err := c.UnpublishChapter(chapterID, changeTime(u.clock)); err != nil {
		return inbound.CourseDetailView{}, err
	}

	if err := saveCourse(ctx, u.repo, stored); err != nil {
		return inbound.CourseDetailView{}, err
	}
	return detailView(c, stored.Version+1), nil
}
