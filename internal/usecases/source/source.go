// Package source holds the application operations for reference sources.
//
// A source is its own aggregate root, so every operation loads one source,
// changes it through a domain method and saves it again with the version it
// was loaded at. File bytes live outside this package and outside PostgreSQL.
//
// The package imports the domain, the inbound port models and the outbound
// port interfaces. It holds no HTTP, database or framework code.
package source

import (
	"context"
	"errors"
	"time"

	domainreferencesource "github.com/seplatform/backend/internal/domain/referencesource"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

type description struct {
	title         domainreferencesource.Title
	sourceType    domainreferencesource.SourceType
	bibliographic domainreferencesource.Bibliographic
	accessPolicy  domainreferencesource.AccessPolicy
	policies      domainreferencesource.Policies
	rightsHolder  string
	licenseNote   string
	ownerID       string
}

func parseDescription(
	title, sourceType,
	authors, edition string,
	publicationYear int,
	publisher, url, versionLabel, isbn, language,
	accessPolicy string,
	allowProcessing, allowQuotation, allowRedistribution bool,
	maxExcerptChars int,
	rightsHolder, licenseNote, ownerID string,
) (description, error) {
	parsedTitle, err := domainreferencesource.NewTitle(title)
	if err != nil {
		return description{}, err
	}
	parsedType, err := domainreferencesource.ParseSourceType(sourceType)
	if err != nil {
		return description{}, err
	}
	bibliographic, err := domainreferencesource.NewBibliographic(authors, edition, publicationYear, publisher, url, versionLabel, isbn, language)
	if err != nil {
		return description{}, err
	}
	parsedAccess, err := domainreferencesource.ParseAccessPolicy(accessPolicy)
	if err != nil {
		return description{}, err
	}
	policies, err := domainreferencesource.NewPolicies(allowProcessing, allowQuotation, allowRedistribution, maxExcerptChars)
	if err != nil {
		return description{}, err
	}
	return description{
		title:         parsedTitle,
		sourceType:    parsedType,
		bibliographic: bibliographic,
		accessPolicy:  parsedAccess,
		policies:      policies,
		rightsHolder:  rightsHolder,
		licenseNote:   licenseNote,
		ownerID:       ownerID,
	}, nil
}

func loadSource(ctx context.Context, repo outbound.ReferenceSourceRepository, rawID string, actor inbound.Identity) (outbound.StoredReferenceSource, error) {
	if actor.UserID == "" {
		return outbound.StoredReferenceSource{}, customerrors.Unauthorized("authentication_required", "authentication is required")
	}
	id, err := domainreferencesource.NewID(rawID)
	if err != nil {
		return outbound.StoredReferenceSource{}, err
	}
	stored, err := repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, outbound.ErrReferenceSourceNotFound) {
			return outbound.StoredReferenceSource{}, notFound()
		}
		return outbound.StoredReferenceSource{}, customerrors.Wrap(err, customerrors.KindInternal, "reference_source_load_failed", "reference source could not be loaded")
	}
	if stored.Source == nil || !ownedBy(stored.Source, actor) {
		return outbound.StoredReferenceSource{}, notFound()
	}
	return stored, nil
}

// ownedBy reports whether the caller owns the source. A source that belongs to
// another user is reported as not found, so the API does not reveal that it
// exists.
func ownedBy(source *domainreferencesource.ReferenceSource, actor inbound.Identity) bool {
	return source.OwnerID() != "" && source.OwnerID() == actor.UserID
}

func notFound() error {
	return customerrors.NotFound("reference_source_not_found", "reference source was not found")
}

func saveSource(ctx context.Context, repo outbound.ReferenceSourceRepository, stored outbound.StoredReferenceSource) error {
	if err := repo.Update(ctx, stored); err != nil {
		if errors.Is(err, outbound.ErrReferenceSourceConflict) {
			return customerrors.Conflict("reference_source_conflict", "reference source changed since it was loaded; load it again")
		}
		return customerrors.Wrap(err, customerrors.KindInternal, "reference_source_update_failed", "reference source could not be updated")
	}
	return nil
}

func changeTime(clock func() time.Time) time.Time {
	return clock().UTC()
}

func detailView(source *domainreferencesource.ReferenceSource) inbound.ReferenceSourceView {
	assets := source.Assets()
	assetViews := make([]inbound.SourceAssetView, 0, len(assets))
	for _, a := range assets {
		assetViews = append(assetViews, assetView(a))
	}
	b := source.Bibliographic()
	p := source.Policies()
	return inbound.ReferenceSourceView{
		ID:                  source.ID().String(),
		Title:               source.Title().String(),
		SourceType:          string(source.SourceType()),
		Authors:             b.Authors(),
		Edition:             b.Edition(),
		PublicationYear:     b.PublicationYear(),
		Publisher:           b.Publisher(),
		URL:                 b.URL(),
		VersionLabel:        b.VersionLabel(),
		ISBN:                b.ISBN(),
		Language:            b.Language(),
		AccessPolicy:        string(source.AccessPolicy()),
		AllowProcessing:     p.AllowProcessing(),
		AllowQuotation:      p.AllowQuotation(),
		AllowRedistribution: p.AllowRedistribution(),
		MaxExcerptChars:     p.MaxExcerptChars(),
		RightsHolder:        source.RightsHolder(),
		LicenseNote:         source.LicenseNote(),
		OwnerID:             source.OwnerID(),
		Status:              string(source.Status()),
		Assets:              assetViews,
		CreatedAt:           source.CreatedAt(),
		UpdatedAt:           source.UpdatedAt(),
	}
}

func assetView(a domainreferencesource.SourceAsset) inbound.SourceAssetView {
	return inbound.SourceAssetView{
		ID:               a.ID().String(),
		StorageKey:       a.StorageKey(),
		OriginalFilename: a.OriginalFilename(),
		ContentType:      a.ContentType(),
		SizeBytes:        a.SizeBytes(),
		Checksum:         a.Checksum(),
		Status:           string(a.Status()),
		UploadedAt:       a.UploadedAt(),
	}
}

func listItem(source *domainreferencesource.ReferenceSource) inbound.ReferenceSourceListItem {
	return inbound.ReferenceSourceListItem{
		ID:           source.ID().String(),
		Title:        source.Title().String(),
		SourceType:   string(source.SourceType()),
		AccessPolicy: string(source.AccessPolicy()),
		Status:       string(source.Status()),
		AssetCount:   source.AssetCount(),
		CreatedAt:    source.CreatedAt(),
		UpdatedAt:    source.UpdatedAt(),
	}
}
