package source

import (
	"context"
	"time"

	domainreferencesource "github.com/seplatform/backend/internal/domain/referencesource"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

// AddSourceAsset registers an uploaded file for a source.
type AddSourceAsset struct {
	repo  outbound.ReferenceSourceRepository
	ids   outbound.IDGenerator
	clock func() time.Time
}

var _ inbound.SourceAssetAdder = (*AddSourceAsset)(nil)

// NewAddSourceAsset builds the use case.
func NewAddSourceAsset(repo outbound.ReferenceSourceRepository, ids outbound.IDGenerator, clock func() time.Time) *AddSourceAsset {
	return &AddSourceAsset{repo: repo, ids: ids, clock: clock}
}

// AddAsset creates the asset metadata through the source aggregate.
func (u *AddSourceAsset) AddAsset(ctx context.Context, in inbound.AddSourceAssetInput) (inbound.ReferenceSourceView, error) {
	sourceID, err := domainreferencesource.NewID(in.SourceID)
	if err != nil {
		return inbound.ReferenceSourceView{}, err
	}
	stored, err := loadSource(ctx, u.repo, sourceID.String(), in.Actor)
	if err != nil {
		return inbound.ReferenceSourceView{}, err
	}

	rawID, err := u.ids.NewID(ctx)
	if err != nil {
		return inbound.ReferenceSourceView{}, customerrors.Wrap(err, customerrors.KindInternal, "reference_asset_id_generation_failed", "source asset id could not be made")
	}
	assetID, err := domainreferencesource.NewAssetID(rawID)
	if err != nil {
		return inbound.ReferenceSourceView{}, err
	}
	now := changeTime(u.clock)
	asset, err := domainreferencesource.NewSourceAsset(assetID, in.StorageKey, in.OriginalFilename, in.ContentType, in.SizeBytes, in.Checksum, now)
	if err != nil {
		return inbound.ReferenceSourceView{}, err
	}
	if err := stored.Source.AddAsset(asset, now); err != nil {
		return inbound.ReferenceSourceView{}, err
	}
	if err := saveSource(ctx, u.repo, stored); err != nil {
		return inbound.ReferenceSourceView{}, err
	}
	return detailView(stored.Source), nil
}
