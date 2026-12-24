package course

import (
	"context"
	"time"

	"github.com/seplatform/backend/internal/domain/chapter"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// RemoveChapter deletes one chapter from a draft course.
type RemoveChapter struct {
	repo  outbound.CourseRepository
	clock func() time.Time
}

var _ inbound.ChapterRemover = (*RemoveChapter)(nil)

// NewRemoveChapter builds the use case. No dependency may be nil.
func NewRemoveChapter(repo outbound.CourseRepository, clock func() time.Time) *RemoveChapter {
	return &RemoveChapter{repo: repo, clock: clock}
}

// RemoveChapter removes the chapter through the course, so the order closes
// the gap.
func (u *RemoveChapter) RemoveChapter(ctx context.Context, in inbound.RemoveChapterInput) (inbound.CourseDetailView, error) {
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

	if err := c.RemoveChapter(chapterID, changeTime(u.clock)); err != nil {
		return inbound.CourseDetailView{}, err
	}

	if err := saveCourse(ctx, u.repo, stored); err != nil {
		return inbound.CourseDetailView{}, err
	}
	return detailView(c, stored.Version+1), nil
}
