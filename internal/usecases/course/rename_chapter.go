package course

import (
	"context"
	"time"

	"github.com/seplatform/backend/internal/domain/chapter"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// RenameChapter changes one chapter title.
type RenameChapter struct {
	repo  outbound.CourseRepository
	clock func() time.Time
}

var _ inbound.ChapterRenamer = (*RenameChapter)(nil)

// NewRenameChapter builds the use case. No dependency may be nil.
func NewRenameChapter(repo outbound.CourseRepository, clock func() time.Time) *RenameChapter {
	return &RenameChapter{repo: repo, clock: clock}
}

// RenameChapter renames the chapter through the course and stores the course.
func (u *RenameChapter) RenameChapter(ctx context.Context, in inbound.RenameChapterInput) (inbound.CourseDetailView, error) {
	if err := authorizeAuthor(in.Actor); err != nil {
		return inbound.CourseDetailView{}, err
	}
	title, err := chapter.NewTitle(in.Title)
	if err != nil {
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

	if err := c.RenameChapter(chapterID, title, changeTime(u.clock)); err != nil {
		return inbound.CourseDetailView{}, err
	}

	if err := saveCourse(ctx, u.repo, stored); err != nil {
		return inbound.CourseDetailView{}, err
	}
	return detailView(c, stored.Version+1), nil
}
