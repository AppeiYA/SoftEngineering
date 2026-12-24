package source

import (
	"context"
	"time"

	domainreferencesource "github.com/seplatform/backend/internal/domain/referencesource"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// UpdateSource replaces the descriptive fields of one source.
type UpdateSource struct {
	repo  outbound.ReferenceSourceRepository
	clock func() time.Time
}

var _ inbound.ReferenceSourceUpdater = (*UpdateSource)(nil)

// NewUpdateSource builds the use case.
func NewUpdateSource(repo outbound.ReferenceSourceRepository, clock func() time.Time) *UpdateSource {
	return &UpdateSource{repo: repo, clock: clock}
}

// Update loads the source, applies all validated fields and saves it.
func (u *UpdateSource) Update(ctx context.Context, in inbound.UpdateReferenceSourceInput) (inbound.ReferenceSourceView, error) {
	id, err := domainreferencesource.NewID(in.SourceID)
	if err != nil {
		return inbound.ReferenceSourceView{}, err
	}
	desc, err := parseDescription(
		in.Title, in.SourceType,
		in.Authors, in.Edition, in.PublicationYear, in.Publisher, in.URL, in.VersionLabel, in.ISBN, in.Language,
		in.AccessPolicy,
		in.AllowProcessing, in.AllowQuotation, in.AllowRedistribution, in.MaxExcerptChars,
		in.RightsHolder, in.LicenseNote, in.OwnerID,
	)
	if err != nil {
		return inbound.ReferenceSourceView{}, err
	}

	stored, err := loadSource(ctx, u.repo, id.String(), in.Actor)
	if err != nil {
		return inbound.ReferenceSourceView{}, err
	}
	if err := stored.Source.UpdateMetadata(
		desc.title, desc.sourceType, desc.bibliographic, desc.accessPolicy, desc.policies,
		desc.rightsHolder, desc.licenseNote, desc.ownerID, changeTime(u.clock),
	); err != nil {
		return inbound.ReferenceSourceView{}, err
	}
	if err := saveSource(ctx, u.repo, stored); err != nil {
		return inbound.ReferenceSourceView{}, err
	}
	return detailView(stored.Source), nil
}
