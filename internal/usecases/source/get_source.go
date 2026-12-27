package source

import (
	"context"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// GetSource returns one source with its assets.
type GetSource struct {
	repo outbound.ReferenceSourceRepository
}

var _ inbound.ReferenceSourceGetter = (*GetSource)(nil)

// NewGetSource builds the use case.
func NewGetSource(repo outbound.ReferenceSourceRepository) *GetSource {
	return &GetSource{repo: repo}
}

// Get loads the aggregate and maps it to the detail view.
func (u *GetSource) Get(ctx context.Context, in inbound.GetReferenceSourceInput) (inbound.ReferenceSourceView, error) {
	stored, err := loadSource(ctx, u.repo, in.SourceID, in.Actor)
	if err != nil {
		return inbound.ReferenceSourceView{}, err
	}
	return detailView(stored.Source), nil
}
