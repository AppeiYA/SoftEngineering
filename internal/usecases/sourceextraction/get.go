package sourceextraction

import (
	"context"

	domainsourceextraction "github.com/seplatform/backend/internal/domain/sourceextraction"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// Get returns one extraction with its ordered segments.
type Get struct {
	repo outbound.SourceExtractionRepository
}

var _ inbound.SourceExtractionGetter = (*Get)(nil)

// NewGet builds the use case.
func NewGet(repo outbound.SourceExtractionRepository) *Get {
	return &Get{repo: repo}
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
	return extractionView(stored.Extraction, true), nil
}
