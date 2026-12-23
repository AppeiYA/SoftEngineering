package course

import (
	"context"
	"time"

	"github.com/seplatform/backend/internal/domain/chapter"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

// AddChapter appends a draft chapter to a draft course.
type AddChapter struct {
	repo  outbound.CourseRepository
	ids   outbound.IDGenerator
	clock func() time.Time
}

var _ inbound.ChapterAdder = (*AddChapter)(nil)

// NewAddChapter builds the use case. No dependency may be nil.
func NewAddChapter(repo outbound.CourseRepository, ids outbound.IDGenerator, clock func() time.Time) *AddChapter {
	return &AddChapter{repo: repo, ids: ids, clock: clock}
}

// AddChapter builds the chapter through the course, so the aggregate keeps
// the order and the draft rule.
func (u *AddChapter) AddChapter(ctx context.Context, in inbound.AddChapterInput) (inbound.CourseDetailView, error) {
	if err := authorizeAuthor(in.Actor); err != nil {
		return inbound.CourseDetailView{}, err
	}
	title, err := chapter.NewTitle(in.Title)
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

	rawID, err := u.ids.NewID(ctx)
	if err != nil {
		return inbound.CourseDetailView{}, customerrors.Wrap(err, customerrors.KindInternal, "chapter_id_generation_failed", "chapter id could not be made")
	}
	id, err := chapter.NewID(rawID)
	if err != nil {
		return inbound.CourseDetailView{}, err
	}

	if _, err := c.AddChapter(id, title, changeTime(u.clock)); err != nil {
		return inbound.CourseDetailView{}, err
	}

	if err := saveCourse(ctx, u.repo, stored); err != nil {
		return inbound.CourseDetailView{}, err
	}
	return detailView(c, stored.Version+1), nil
}
