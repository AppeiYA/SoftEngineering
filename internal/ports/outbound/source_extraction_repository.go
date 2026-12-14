package outbound

import (
	"context"
	"errors"

	"github.com/seplatform/backend/internal/domain/sourceextraction"
)

// ErrSourceExtractionNotFound says that an extraction does not exist.
var ErrSourceExtractionNotFound = errors.New("source extraction not found")

// ErrSourceExtractionConflict says that the stored extraction changed after
// it was loaded, so the write was refused.
var ErrSourceExtractionConflict = errors.New("source extraction was changed by another writer")

// StoredSourceExtraction is a loaded extraction with its optimistic version.
type StoredSourceExtraction struct {
	Extraction *sourceextraction.Extraction
	Version    int64
}

// SourceExtractionFilter selects one page of extractions.
type SourceExtractionFilter struct {
	Limit  int
	Offset int
}

// SourceExtractionRepository stores and loads whole SourceExtraction
// aggregates, including their ordered segments.
type SourceExtractionRepository interface {
	Create(ctx context.Context, extraction *sourceextraction.Extraction) error
	Update(ctx context.Context, stored StoredSourceExtraction) error
	FindByID(ctx context.Context, id sourceextraction.ID) (StoredSourceExtraction, error)
	ListBySource(ctx context.Context, sourceID sourceextraction.SourceID, filter SourceExtractionFilter) (items []*sourceextraction.Extraction, total int, err error)
	NextNumber(ctx context.Context, sourceID sourceextraction.SourceID) (int, error)
}
