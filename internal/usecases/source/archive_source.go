package source

import (
	"context"
	"time"

	domainreferencesource "github.com/seplatform/backend/internal/domain/referencesource"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// ArchiveSource archives one source.
type ArchiveSource struct {
	repo  outbound.ReferenceSourceRepository
	clock func() time.Time
}

var _ inbound.ReferenceSourceArchiver = (*ArchiveSource)(nil)

// NewArchiveSource builds the use case.
func NewArchiveSource(repo outbound.ReferenceSourceRepository, clock func() time.Time) *ArchiveSource {
	return &ArchiveSource{repo: repo, clock: clock}
}

// Archive loads the source, archives it and saves it.
func (u *ArchiveSource) Archive(ctx context.Context, in inbound.ArchiveReferenceSourceInput) (inbound.ReferenceSourceView, error) {
	id, err := domainreferencesource.NewID(in.SourceID)
	if err != nil {
		return inbound.ReferenceSourceView{}, err
	}
	stored, err := loadSource(ctx, u.repo, id.String(), in.Actor)
	if err != nil {
		return inbound.ReferenceSourceView{}, err
	}
	if err := stored.Source.Archive(changeTime(u.clock)); err != nil {
		return inbound.ReferenceSourceView{}, err
	}
	if err := saveSource(ctx, u.repo, stored); err != nil {
		return inbound.ReferenceSourceView{}, err
	}
	return detailView(stored.Source), nil
}
