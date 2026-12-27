package sourceanalysis

import (
	"context"

	domainsourceanalysis "github.com/seplatform/backend/internal/domain/sourceanalysis"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

// Get returns one analysis to its owner.
type Get struct {
	analyses outbound.SourceAnalysisRepository
}

var _ inbound.SourceAnalysisGetter = (*Get)(nil)

// NewGet builds the use case.
func NewGet(analyses outbound.SourceAnalysisRepository) *Get {
	return &Get{analyses: analyses}
}

// Get loads the analysis and checks that the caller owns it.
func (u *Get) Get(ctx context.Context, in inbound.GetSourceAnalysisInput) (inbound.SourceAnalysisView, error) {
	if in.Actor.UserID == "" {
		return inbound.SourceAnalysisView{}, customerrors.Unauthorized("authentication_required", "authentication is required")
	}
	analysisID, err := domainsourceanalysis.NewID(in.AnalysisID)
	if err != nil {
		return inbound.SourceAnalysisView{}, customerrors.NotFound("source_analysis_not_found", "source analysis was not found")
	}
	stored, err := loadAnalysis(ctx, u.analyses, analysisID)
	if err != nil {
		return inbound.SourceAnalysisView{}, err
	}
	if err := requireOwner(stored.Analysis, in.Actor); err != nil {
		return inbound.SourceAnalysisView{}, err
	}
	return analysisView(stored.Analysis), nil
}
