package course

import (
	"context"
	"time"

	"github.com/seplatform/backend/internal/domain/chapter"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// MoveChapter moves one chapter to a new position in its course.
type MoveChapter struct {
	repo  outbound.CourseRepository
	clock func() time.Time
}

var _ inbound.ChapterMover = (*MoveChapter)(nil)

// NewMoveChapter builds the use case. No dependency may be nil.
func NewMoveChapter(repo outbound.CourseRepository, clock func() time.Time) *MoveChapter {
	return &MoveChapter{repo: repo, clock: clock}
}

// MoveChapter checks the new position and moves the chapter through the
// course, so the other positions stay contiguous.
func (u *MoveChapter) MoveChapter(ctx context.Context, in inbound.MoveChapterInput) (inbound.CourseDetailView, error) {
	if err := authorizeAuthor(in.Actor); err != nil {
		return inbound.CourseDetailView{}, err
	}
	chapterID, err := chapter.NewID(in.ChapterID)
	if err != nil {
		return inbound.CourseDetailView{}, err
	}
	position, err := chapter.NewPosition(in.Position)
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

	if err := c.MoveChapter(chapterID, position, changeTime(u.clock)); err != nil {
		return inbound.CourseDetailView{}, err
	}

	if err := saveCourse(ctx, u.repo, stored); err != nil {
		return inbound.CourseDetailView{}, err
	}
	return detailView(c, stored.Version+1), nil
}
