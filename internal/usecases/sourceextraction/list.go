package sourceextraction

import (
	"context"

	domainsourceextraction "github.com/seplatform/backend/internal/domain/sourceextraction"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

// List returns one page of a source's extractions.
type List struct {
	repo outbound.SourceExtractionRepository
}

var _ inbound.SourceExtractionLister = (*List)(nil)

// NewList builds the use case.
func NewList(repo outbound.SourceExtractionRepository) *List {
	return &List{repo: repo}
}

// List applies paging defaults, loads one page and maps it to list items.
func (u *List) List(ctx context.Context, in inbound.ListSourceExtractionsInput) (inbound.SourceExtractionList, error) {
	sourceID, err := domainsourceextraction.NewSourceID(in.SourceID)
	if err != nil {
		return inbound.SourceExtractionList{}, err
	}
	page, pageSize := paging(in.Page, in.PageSize)
	items, total, err := u.repo.ListBySource(ctx, sourceID, outbound.SourceExtractionFilter{
		Limit:  pageSize,
		Offset: (page - 1) * pageSize,
	})
	if err != nil {
		return inbound.SourceExtractionList{}, customerrors.Wrap(err, customerrors.KindInternal, "source_extraction_list_failed", "source extractions could not be listed")
	}
	rows := make([]inbound.SourceExtractionListItem, 0, len(items))
	for _, item := range items {
		rows = append(rows, extractionListItem(item))
	}
	return inbound.SourceExtractionList{
		Items:    rows,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}
