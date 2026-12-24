package outbound

import (
	"context"
	"errors"

	"github.com/seplatform/backend/internal/domain/referencesource"
)

// ErrReferenceSourceNotFound says that a source does not exist.
var ErrReferenceSourceNotFound = errors.New("reference source not found")

// ErrReferenceSourceConflict says that the stored source changed after it was
// loaded, so the write was refused.
var ErrReferenceSourceConflict = errors.New("reference source was changed by another writer")

// StoredReferenceSource is a loaded source with the version it was read at.
// The version is a persistence concern and stays outside the domain.
type StoredReferenceSource struct {
	Source  *referencesource.ReferenceSource
	Version int64
}

// ReferenceSourceFilter selects one page of sources. An OwnerID limits the
// page to the sources of that owner.
type ReferenceSourceFilter struct {
	Limit   int
	Offset  int
	OwnerID string
}

// ReferenceSourceRepository stores and loads whole ReferenceSource
// aggregates, including their asset metadata. File bytes are kept elsewhere
// and are not part of this repository.
type ReferenceSourceRepository interface {
	Create(ctx context.Context, source *referencesource.ReferenceSource) error
	Update(ctx context.Context, stored StoredReferenceSource) error
	FindByID(ctx context.Context, id referencesource.ID) (StoredReferenceSource, error)
	List(ctx context.Context, filter ReferenceSourceFilter) (items []*referencesource.ReferenceSource, total int, err error)
}
