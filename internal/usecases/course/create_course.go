package course

import (
	"context"
	"time"

	domaincourse "github.com/seplatform/backend/internal/domain/course"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

// CreateCourse creates a new draft course.
type CreateCourse struct {
	repo  outbound.CourseRepository
	ids   outbound.IDGenerator
	clock func() time.Time
}

var _ inbound.CourseCreator = (*CreateCourse)(nil)

// NewCreateCourse builds the use case. The repository, the ID generator and
// the clock are injected; none of them may be nil.
func NewCreateCourse(repo outbound.CourseRepository, ids outbound.IDGenerator, clock func() time.Time) *CreateCourse {
	return &CreateCourse{repo: repo, ids: ids, clock: clock}
}

// Create validates the input, builds the aggregate and stores it.
func (u *CreateCourse) Create(ctx context.Context, in inbound.CreateCourseInput) (inbound.CourseDetailView, error) {
	if err := authorizeAuthor(in.Actor); err != nil {
		return inbound.CourseDetailView{}, err
	}
	ownerID, err := domaincourse.NewOwnerID(in.Actor.UserID)
	if err != nil {
		return inbound.CourseDetailView{}, err
	}
	title, err := domaincourse.NewTitle(in.Title)
	if err != nil {
		return inbound.CourseDetailView{}, err
	}
	summary, err := domaincourse.NewSummary(in.Summary)
	if err != nil {
		return inbound.CourseDetailView{}, err
	}

	rawID, err := u.ids.NewID(ctx)
	if err != nil {
		return inbound.CourseDetailView{}, customerrors.Wrap(err, customerrors.KindInternal, "course_id_generation_failed", "course id could not be made")
	}
	id, err := domaincourse.NewID(rawID)
	if err != nil {
		return inbound.CourseDetailView{}, err
	}

	c, err := domaincourse.New(id, ownerID, title, summary, changeTime(u.clock))
	if err != nil {
		return inbound.CourseDetailView{}, err
	}

	if err := u.repo.Create(ctx, c); err != nil {
		return inbound.CourseDetailView{}, customerrors.Wrap(err, customerrors.KindInternal, "course_create_failed", "course could not be created")
	}
	return detailView(c, 1), nil
}
