package sourceextraction

import (
	"context"

	domainsourceextraction "github.com/seplatform/backend/internal/domain/sourceextraction"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// Get returns one extraction with its ordered segments. Only the owner of the
// source may read it.
type Get struct {
	repo    outbound.SourceExtractionRepository
	sources outbound.ReferenceSourceRepository
}

var _ inbound.SourceExtractionGetter = (*Get)(nil)

// NewGet builds the use case.
func NewGet(repo outbound.SourceExtractionRepository, sources outbound.ReferenceSourceRepository) *Get {
	return &Get{repo: repo, sources: sources}
}

// Get loads the aggregate and maps it to the detail view.
func (u *Get) Get(ctx context.Context, in inbound.GetSourceExtractionInput) (inbound.SourceExtractionView, error) {
	id, err := domainsourceextraction.NewID(in.ExtractionID)
	if err != nil {
		return inbound.SourceExtractionView{}, err
	}
	stored, err := loadExtraction(ctx, u.repo, id)
	if err != nil {
		return inbound.SourceExtractionView{}, err
	}
	if err := requireExtractionOwner(ctx, u.sources, stored.Extraction, in.Actor); err != nil {
		return inbound.SourceExtractionView{}, err
	}
	return extractionView(stored.Extraction, true), nil
}
