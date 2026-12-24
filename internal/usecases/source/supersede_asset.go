package source

import (
	"context"
	"time"

	domainreferencesource "github.com/seplatform/backend/internal/domain/referencesource"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// SupersedeSourceAsset retires one active asset.
type SupersedeSourceAsset struct {
	repo  outbound.ReferenceSourceRepository
	clock func() time.Time
}

var _ inbound.SourceAssetSuperseder = (*SupersedeSourceAsset)(nil)

// NewSupersedeSourceAsset builds the use case.
func NewSupersedeSourceAsset(repo outbound.ReferenceSourceRepository, clock func() time.Time) *SupersedeSourceAsset {
	return &SupersedeSourceAsset{repo: repo, clock: clock}
}

// SupersedeAsset loads the source, retires the asset and saves it.
func (u *SupersedeSourceAsset) SupersedeAsset(ctx context.Context, in inbound.SupersedeSourceAssetInput) (inbound.ReferenceSourceView, error) {
	sourceID, err := domainreferencesource.NewID(in.SourceID)
	if err != nil {
		return inbound.ReferenceSourceView{}, err
	}
	assetID, err := domainreferencesource.NewAssetID(in.AssetID)
	if err != nil {
		return inbound.ReferenceSourceView{}, err
	}
	stored, err := loadSource(ctx, u.repo, sourceID.String(), in.Actor)
	if err != nil {
		return inbound.ReferenceSourceView{}, err
	}
	if err := stored.Source.SupersedeAsset(assetID, changeTime(u.clock)); err != nil {
		return inbound.ReferenceSourceView{}, err
	}
	if err := saveSource(ctx, u.repo, stored); err != nil {
		return inbound.ReferenceSourceView{}, err
	}
	return detailView(stored.Source), nil
}
