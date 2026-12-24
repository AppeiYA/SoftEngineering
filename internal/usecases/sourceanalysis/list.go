package sourceanalysis

import (
	"context"

	domainsourceextraction "github.com/seplatform/backend/internal/domain/sourceextraction"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

// List returns one page of analyses of one extraction that the caller owns.
type List struct {
	analyses    outbound.SourceAnalysisRepository
	extractions outbound.SourceExtractionRepository
	sources     outbound.ReferenceSourceRepository
}

var _ inbound.SourceAnalysisLister = (*List)(nil)

// NewList builds the use case.
func NewList(
	analyses outbound.SourceAnalysisRepository,
	extractions outbound.SourceExtractionRepository,
	sources outbound.ReferenceSourceRepository,
) *List {
	return &List{analyses: analyses, extractions: extractions, sources: sources}
}

// List checks that the caller owns the source of the extraction, then returns
// one page of its analyses.
func (u *List) List(ctx context.Context, in inbound.ListSourceAnalysesInput) (inbound.SourceAnalysisList, error) {
	if in.Actor.UserID == "" {
		return inbound.SourceAnalysisList{}, customerrors.Unauthorized("authentication_required", "authentication is required")
	}
	extraction, err := loadOwnedExtraction(ctx, u.sources, u.extractions, in.ExtractionID, in.Actor)
	if err != nil {
		return inbound.SourceAnalysisList{}, err
	}
	extractionID, err := domainsourceextraction.NewID(extraction.ID().String())
	if err != nil {
		return inbound.SourceAnalysisList{}, customerrors.NotFound("source_extraction_not_found", "source extraction was not found")
	}
	page, pageSize := paging(in.Page, in.PageSize)
	items, total, err := u.analyses.ListByExtraction(ctx, extractionID, outbound.SourceAnalysisFilter{
		Limit:  pageSize,
		Offset: (page - 1) * pageSize,
	})
	if err != nil {
		return inbound.SourceAnalysisList{}, customerrors.Wrap(err, customerrors.KindInternal, "source_analysis_list_failed", "source analyses could not be listed")
	}
	views := make([]inbound.SourceAnalysisListItem, 0, len(items))
	for _, analysis := range items {
		views = append(views, analysisListItem(analysis))
	}
	return inbound.SourceAnalysisList{Items: views, Total: total, Page: page, PageSize: pageSize}, nil
}
