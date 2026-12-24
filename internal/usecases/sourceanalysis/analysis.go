// Package sourceanalysis holds the application operations for the source
// analysis stage: starting one over exact extractions, processing it in a
// worker with the shared AI port, and reading analyses back.
//
// Starting records a pending analysis and enqueues a job. Processing runs the
// model call and stores the structured findings and evidence. Every evidence
// item points at one exact segment of a declared extraction.
package sourceanalysis

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
	"time"

	domainreferencesource "github.com/seplatform/backend/internal/domain/referencesource"
	domainsourceanalysis "github.com/seplatform/backend/internal/domain/sourceanalysis"
	domainsourceextraction "github.com/seplatform/backend/internal/domain/sourceextraction"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

const (
	defaultPage     = 1
	defaultPageSize = 20
	maxPageSize     = 100

	// PromptID and PromptVersion identify the registered analysis prompt.
	PromptID      = "source_analysis"
	PromptVersion = 1
)

func loadAnalysis(ctx context.Context, repo outbound.SourceAnalysisRepository, id domainsourceanalysis.ID) (outbound.StoredSourceAnalysis, error) {
	stored, err := repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, outbound.ErrSourceAnalysisNotFound) {
			return outbound.StoredSourceAnalysis{}, customerrors.NotFound("source_analysis_not_found", "source analysis was not found")
		}
		return outbound.StoredSourceAnalysis{}, customerrors.Wrap(err, customerrors.KindInternal, "source_analysis_load_failed", "source analysis could not be loaded")
	}
	if stored.Analysis == nil {
		return outbound.StoredSourceAnalysis{}, customerrors.NotFound("source_analysis_not_found", "source analysis was not found")
	}
	return stored, nil
}

// requireOwner checks the stored owner of an analysis. Another user's analysis
// is reported as not found. An empty actor is a trusted background job.
func requireOwner(analysis *domainsourceanalysis.Analysis, actor inbound.Identity) error {
	if actor.UserID == "" {
		return nil
	}
	if analysis.OwnerID() == "" || analysis.OwnerID() != actor.UserID {
		return customerrors.NotFound("source_analysis_not_found", "source analysis was not found")
	}
	return nil
}

// loadOwnedExtraction loads one succeeded extraction and checks that the actor
// owns its source and that the source still allows processing.
func loadOwnedExtraction(
	ctx context.Context,
	sources outbound.ReferenceSourceRepository,
	extractions outbound.SourceExtractionRepository,
	rawID string,
	actor inbound.Identity,
) (*domainsourceextraction.Extraction, error) {
	extractionID, err := domainsourceextraction.NewID(rawID)
	if err != nil {
		return nil, customerrors.Invalid("source_analysis_extraction_invalid", "extraction id is required")
	}
	stored, err := extractions.FindByID(ctx, extractionID)
	if err != nil {
		if errors.Is(err, outbound.ErrSourceExtractionNotFound) {
			return nil, customerrors.NotFound("source_extraction_not_found", "source extraction was not found")
		}
		return nil, customerrors.Wrap(err, customerrors.KindInternal, "source_extraction_load_failed", "source extraction could not be loaded")
	}
	if stored.Extraction == nil {
		return nil, customerrors.NotFound("source_extraction_not_found", "source extraction was not found")
	}
	extraction := stored.Extraction
	if !extraction.IsSucceeded() {
		return nil, customerrors.Conflict("source_extraction_not_ready", "only a succeeded extraction can be analysed")
	}

	sourceID, err := domainreferencesource.NewID(extraction.SourceID().String())
	if err != nil {
		return nil, customerrors.NotFound("reference_source_not_found", "reference source was not found")
	}
	sourceStored, err := sources.FindByID(ctx, sourceID)
	if err != nil {
		if errors.Is(err, outbound.ErrReferenceSourceNotFound) {
			return nil, customerrors.NotFound("reference_source_not_found", "reference source was not found")
		}
		return nil, customerrors.Wrap(err, customerrors.KindInternal, "reference_source_load_failed", "reference source could not be loaded")
	}
	if sourceStored.Source == nil {
		return nil, customerrors.NotFound("reference_source_not_found", "reference source was not found")
	}
	source := sourceStored.Source
	if actor.UserID == "" || source.OwnerID() == "" || source.OwnerID() != actor.UserID {
		return nil, customerrors.NotFound("reference_source_not_found", "reference source was not found")
	}
	if source.IsArchived() {
		return nil, customerrors.Conflict("reference_source_archived", "an archived reference source cannot be analysed")
	}
	if !source.Policies().AllowProcessing() {
		return nil, customerrors.Conflict("reference_source_processing_not_allowed", "this reference source does not allow processing")
	}
	return extraction, nil
}

// fingerprint hashes the full input identity of an analysis, so a repeated
// start with the same inputs is recognisable and an audit can compare runs.
func fingerprint(refs []domainsourceanalysis.ExtractionRef, promptID string, promptVersion int) string {
	parts := make([]string, 0, len(refs))
	for _, ref := range refs {
		parts = append(parts, strings.Join([]string{
			ref.ExtractionID, ref.SourceID, ref.AssetChecksum, ref.ParserName, ref.ParserVersion,
		}, "|"))
	}
	sort.Strings(parts)
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n") + "\n" + promptID + "#" + itoa(promptVersion)))
	return hex.EncodeToString(sum[:])
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := make([]byte, 0, 10)
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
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

func saveAnalysis(ctx context.Context, repo outbound.SourceAnalysisRepository, stored outbound.StoredSourceAnalysis) error {
	if err := repo.Update(ctx, stored); err != nil {
		if errors.Is(err, outbound.ErrSourceAnalysisConflict) {
			return customerrors.Conflict("source_analysis_conflict", "source analysis changed since it was loaded; load it again")
		}
		if errors.Is(err, outbound.ErrSourceAnalysisNotFound) {
			return customerrors.NotFound("source_analysis_not_found", "source analysis was not found")
		}
		return customerrors.Wrap(err, customerrors.KindInternal, "source_analysis_update_failed", "source analysis could not be updated")
	}
	return nil
}

func analysisView(analysis *domainsourceanalysis.Analysis) inbound.SourceAnalysisView {
	refs := analysis.Extractions()
	refViews := make([]inbound.SourceExtractionRefView, 0, len(refs))
	for _, ref := range refs {
		refViews = append(refViews, inbound.SourceExtractionRefView{
			ExtractionID:  ref.ExtractionID,
			SourceID:      ref.SourceID,
			AssetChecksum: ref.AssetChecksum,
			ParserName:    ref.ParserName,
			ParserVersion: ref.ParserVersion,
		})
	}
	findings := analysis.Findings()
	findingViews := make([]inbound.SourceFindingView, 0, len(findings))
	for _, finding := range findings {
		findingViews = append(findingViews, inbound.SourceFindingView{
			ID:     finding.ID(),
			Kind:   string(finding.Kind()),
			Title:  finding.Title(),
			Detail: finding.Detail(),
		})
	}
	evidence := analysis.Evidence()
	evidenceViews := make([]inbound.SourceEvidenceView, 0, len(evidence))
	for _, item := range evidence {
		evidenceViews = append(evidenceViews, inbound.SourceEvidenceView{
			ID:             item.ID(),
			ExtractionID:   item.ExtractionID(),
			SegmentID:      item.SegmentID(),
			Claim:          item.Claim(),
			TextHash:       item.TextHash(),
			Preview:        item.Preview(),
			PageStart:      item.PageStart(),
			PageEnd:        item.PageEnd(),
			SlideStart:     item.SlideStart(),
			SlideEnd:       item.SlideEnd(),
			ParagraphStart: item.ParagraphStart(),
			ParagraphEnd:   item.ParagraphEnd(),
			CharStart:      item.CharStart(),
			CharEnd:        item.CharEnd(),
		})
	}
	return inbound.SourceAnalysisView{
		ID:               analysis.ID().String(),
		OwnerID:          analysis.OwnerID(),
		Status:           string(analysis.Status()),
		InputFingerprint: analysis.InputFingerprint(),
		PromptID:         analysis.PromptID(),
		PromptVersion:    analysis.PromptVersion(),
		Provider:         analysis.Provider(),
		Model:            analysis.Model(),
		FailureReason:    analysis.FailureReason(),
		Extractions:      refViews,
		Findings:         findingViews,
		Evidence:         evidenceViews,
		StartedAt:        analysis.StartedAt(),
		FinishedAt:       analysis.FinishedAt(),
		CreatedAt:        analysis.CreatedAt(),
		UpdatedAt:        analysis.UpdatedAt(),
	}
}

func analysisListItem(analysis *domainsourceanalysis.Analysis) inbound.SourceAnalysisListItem {
	return inbound.SourceAnalysisListItem{
		ID:            analysis.ID().String(),
		OwnerID:       analysis.OwnerID(),
		Status:        string(analysis.Status()),
		PromptID:      analysis.PromptID(),
		PromptVersion: analysis.PromptVersion(),
		Provider:      analysis.Provider(),
		Model:         analysis.Model(),
		FindingCount:  len(analysis.Findings()),
		EvidenceCount: len(analysis.Evidence()),
		CreatedAt:     analysis.CreatedAt(),
		UpdatedAt:     analysis.UpdatedAt(),
	}
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
