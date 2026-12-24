// Package sourceextraction holds the application operations for extraction
// attempts: starting one, processing one in a worker, and reading them back.
//
// An extraction belongs to one exact asset checksum and one parser version.
// Starting never processes anything inline; it records a pending attempt and
// enqueues a job. Processing is a separate command so the API and a worker can
// run in different processes.
//
// The package imports the domain, the inbound port models and the outbound
// port interfaces. It holds no HTTP, database or parser-specific code.
package sourceextraction

import (
	"context"
	"errors"

	domainreferencesource "github.com/seplatform/backend/internal/domain/referencesource"
	domainsourceextraction "github.com/seplatform/backend/internal/domain/sourceextraction"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

const (
	defaultPage     = 1
	defaultPageSize = 20
	maxPageSize     = 100
)

func loadExtraction(ctx context.Context, repo outbound.SourceExtractionRepository, id domainsourceextraction.ID) (outbound.StoredSourceExtraction, error) {
	stored, err := repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, outbound.ErrSourceExtractionNotFound) {
			return outbound.StoredSourceExtraction{}, customerrors.NotFound("source_extraction_not_found", "source extraction was not found")
		}
		return outbound.StoredSourceExtraction{}, customerrors.Wrap(err, customerrors.KindInternal, "source_extraction_load_failed", "source extraction could not be loaded")
	}
	if stored.Extraction == nil {
		return outbound.StoredSourceExtraction{}, customerrors.NotFound("source_extraction_not_found", "source extraction was not found")
	}
	return stored, nil
}

// requireOwnedSource loads the source of an operation and reports it as not
// found when it is missing or belongs to another user. The extraction routes
// use this so a caller cannot read or start work on another author's source.
func requireOwnedSource(ctx context.Context, sources outbound.ReferenceSourceRepository, rawSourceID string, actor inbound.Identity) error {
	if actor.UserID == "" {
		return customerrors.Unauthorized("authentication_required", "authentication is required")
	}
	id, err := domainreferencesource.NewID(rawSourceID)
	if err != nil {
		return customerrors.NotFound("reference_source_not_found", "reference source was not found")
	}
	stored, err := sources.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, outbound.ErrReferenceSourceNotFound) {
			return customerrors.NotFound("reference_source_not_found", "reference source was not found")
		}
		return customerrors.Wrap(err, customerrors.KindInternal, "reference_source_load_failed", "reference source could not be loaded")
	}
	if stored.Source == nil || stored.Source.OwnerID() == "" || stored.Source.OwnerID() != actor.UserID {
		return customerrors.NotFound("reference_source_not_found", "reference source was not found")
	}
	return nil
}

// requireExtractionOwner checks that the caller owns the source of one
// extraction. Another owner's extraction is reported as not found.
func requireExtractionOwner(ctx context.Context, sources outbound.ReferenceSourceRepository, extraction *domainsourceextraction.Extraction, actor inbound.Identity) error {
	if actor.UserID == "" {
		return customerrors.Unauthorized("authentication_required", "authentication is required")
	}
	id, err := domainreferencesource.NewID(extraction.SourceID().String())
	if err != nil {
		return customerrors.NotFound("source_extraction_not_found", "source extraction was not found")
	}
	stored, err := sources.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, outbound.ErrReferenceSourceNotFound) {
			return customerrors.NotFound("source_extraction_not_found", "source extraction was not found")
		}
		return customerrors.Wrap(err, customerrors.KindInternal, "reference_source_load_failed", "reference source could not be loaded")
	}
	if stored.Source == nil || stored.Source.OwnerID() == "" || stored.Source.OwnerID() != actor.UserID {
		return customerrors.NotFound("source_extraction_not_found", "source extraction was not found")
	}
	return nil
}

func saveExtraction(ctx context.Context, repo outbound.SourceExtractionRepository, stored outbound.StoredSourceExtraction) error {
	if err := repo.Update(ctx, stored); err != nil {
		if errors.Is(err, outbound.ErrSourceExtractionConflict) {
			return customerrors.Conflict("source_extraction_conflict", "source extraction changed since it was loaded; load it again")
		}
		if errors.Is(err, outbound.ErrSourceExtractionNotFound) {
			return customerrors.NotFound("source_extraction_not_found", "source extraction was not found")
		}
		return customerrors.Wrap(err, customerrors.KindInternal, "source_extraction_update_failed", "source extraction could not be updated")
	}
	return nil
}

func paging(page, pageSize int) (int, int) {
	if page < 1 {
		page = defaultPage
	}
	if pageSize < 1 {
		pageSize = defaultPageSize
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}
	return page, pageSize
}

func extractionView(extraction *domainsourceextraction.Extraction, includeSegments bool) inbound.SourceExtractionView {
	view := inbound.SourceExtractionView{
		ID:            extraction.ID().String(),
		SourceID:      extraction.SourceID().String(),
		AssetID:       extraction.AssetID().String(),
		AssetChecksum: extraction.AssetChecksum(),
		Number:        extraction.Number(),
		Status:        string(extraction.Status()),
		ParserName:    extraction.ParserName(),
		ParserVersion: extraction.ParserVersion(),
		ArtifactRef:   extraction.ArtifactRef(),
		FailureReason: extraction.FailureReason(),
		SegmentCount:  extraction.SegmentCount(),
		StartedAt:     extraction.StartedAt(),
		FinishedAt:    extraction.FinishedAt(),
		CreatedAt:     extraction.CreatedAt(),
		UpdatedAt:     extraction.UpdatedAt(),
	}
	if !includeSegments {
		return view
	}
	segments := extraction.Segments()
	views := make([]inbound.SourceSegmentView, 0, len(segments))
	for _, s := range segments {
		views = append(views, inbound.SourceSegmentView{
			ID:             s.ID(),
			ParentID:       s.ParentID(),
			Kind:           string(s.Kind()),
			Label:          s.Label(),
			PageStart:      s.PageStart(),
			PageEnd:        s.PageEnd(),
			SlideStart:     s.SlideStart(),
			SlideEnd:       s.SlideEnd(),
			ChapterLabel:   s.ChapterLabel(),
			SectionLabel:   s.SectionLabel(),
			ParagraphStart: s.ParagraphStart(),
			ParagraphEnd:   s.ParagraphEnd(),
			CharStart:      s.CharStart(),
			CharEnd:        s.CharEnd(),
			Order:          s.Order(),
			TextHash:       s.TextHash(),
			Preview:        s.Preview(),
		})
	}
	view.Segments = views
	return view
}

func extractionListItem(extraction *domainsourceextraction.Extraction) inbound.SourceExtractionListItem {
	return inbound.SourceExtractionListItem{
		ID:            extraction.ID().String(),
		SourceID:      extraction.SourceID().String(),
		AssetID:       extraction.AssetID().String(),
		AssetChecksum: extraction.AssetChecksum(),
		Number:        extraction.Number(),
		Status:        string(extraction.Status()),
		ParserName:    extraction.ParserName(),
		ParserVersion: extraction.ParserVersion(),
		SegmentCount:  extraction.SegmentCount(),
		CreatedAt:     extraction.CreatedAt(),
		UpdatedAt:     extraction.UpdatedAt(),
	}
}
