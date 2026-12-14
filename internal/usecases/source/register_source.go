package source

import (
	"context"
	"time"

	domainreferencesource "github.com/seplatform/backend/internal/domain/referencesource"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

// RegisterSource creates a new reference source.
type RegisterSource struct {
	repo  outbound.ReferenceSourceRepository
	ids   outbound.IDGenerator
	clock func() time.Time
}

var _ inbound.ReferenceSourceRegister = (*RegisterSource)(nil)

// NewRegisterSource builds the use case. No dependency may be nil.
func NewRegisterSource(repo outbound.ReferenceSourceRepository, ids outbound.IDGenerator, clock func() time.Time) *RegisterSource {
	return &RegisterSource{repo: repo, ids: ids, clock: clock}
}

// Register validates the input, builds the aggregate and stores it.
func (u *RegisterSource) Register(ctx context.Context, in inbound.RegisterReferenceSourceInput) (inbound.ReferenceSourceView, error) {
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

	rawID, err := u.ids.NewID(ctx)
	if err != nil {
		return inbound.ReferenceSourceView{}, customerrors.Wrap(err, customerrors.KindInternal, "reference_source_id_generation_failed", "reference source id could not be made")
	}
	id, err := domainreferencesource.NewID(rawID)
	if err != nil {
		return inbound.ReferenceSourceView{}, err
	}

	source, err := domainreferencesource.NewReferenceSource(
		id, desc.title, desc.sourceType, desc.bibliographic, desc.accessPolicy, desc.policies,
		desc.rightsHolder, desc.licenseNote, desc.ownerID, changeTime(u.clock),
	)
	if err != nil {
		return inbound.ReferenceSourceView{}, err
	}

	if err := u.repo.Create(ctx, source); err != nil {
		return inbound.ReferenceSourceView{}, customerrors.Wrap(err, customerrors.KindInternal, "reference_source_create_failed", "reference source could not be created")
	}
	return detailView(source), nil
}
