package outbound

import (
	"context"
	"errors"

	"github.com/seplatform/backend/internal/domain/sourceanalysis"
	"github.com/seplatform/backend/internal/domain/sourceextraction"
)

// ErrSourceAnalysisNotFound says that an analysis does not exist.
var ErrSourceAnalysisNotFound = errors.New("source analysis not found")

// ErrSourceAnalysisConflict says that the stored analysis changed after it was
// loaded, so the write was refused.
var ErrSourceAnalysisConflict = errors.New("source analysis was changed by another writer")

// StoredSourceAnalysis is a loaded analysis with its optimistic version.
type StoredSourceAnalysis struct {
	Analysis *sourceanalysis.Analysis
	Version  int64
}

// SourceAnalysisFilter selects one page of analyses.
type SourceAnalysisFilter struct {
	Limit  int
	Offset int
}

// SourceAnalysisRepository stores and loads whole SourceAnalysis aggregates,
// including their declared extractions, findings and evidence items.
type SourceAnalysisRepository interface {
	Create(ctx context.Context, analysis *sourceanalysis.Analysis) error
	Update(ctx context.Context, stored StoredSourceAnalysis) error
	FindByID(ctx context.Context, id sourceanalysis.ID) (StoredSourceAnalysis, error)
	ListByExtraction(ctx context.Context, extractionID sourceextraction.ID, filter SourceAnalysisFilter) (items []*sourceanalysis.Analysis, total int, err error)
}
