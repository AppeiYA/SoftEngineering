package sourceanalysis

import (
	"context"
	"strings"
	"time"

	domainsourceanalysis "github.com/seplatform/backend/internal/domain/sourceanalysis"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

// Start records a pending analysis over exact extractions and enqueues the
// processing job. It reads no source text.
type Start struct {
	analyses    outbound.SourceAnalysisRepository
	extractions outbound.SourceExtractionRepository
	sources     outbound.ReferenceSourceRepository
	ids         outbound.IDGenerator
	queue       outbound.JobQueue
	clock       func() time.Time
}

var _ inbound.SourceAnalysisStarter = (*Start)(nil)

// NewStart builds the use case.
func NewStart(
	analyses outbound.SourceAnalysisRepository,
	extractions outbound.SourceExtractionRepository,
	sources outbound.ReferenceSourceRepository,
	ids outbound.IDGenerator,
	queue outbound.JobQueue,
	clock func() time.Time,
) *Start {
	return &Start{analyses: analyses, extractions: extractions, sources: sources, ids: ids, queue: queue, clock: clock}
}

// Start validates every extraction, builds the input fingerprint, creates a
// pending analysis and enqueues it.
func (u *Start) Start(ctx context.Context, in inbound.StartSourceAnalysisInput) (inbound.SourceAnalysisView, error) {
	if in.Actor.UserID == "" {
		return inbound.SourceAnalysisView{}, customerrors.Unauthorized("authentication_required", "authentication is required")
	}
	if len(in.ExtractionIDs) == 0 {
		return inbound.SourceAnalysisView{}, customerrors.Invalid("source_analysis_extractions_required", "at least one extraction id is required")
	}
	seen := make(map[string]bool, len(in.ExtractionIDs))
	rawIDs := make([]string, 0, len(in.ExtractionIDs))
	for _, raw := range in.ExtractionIDs {
		raw = strings.TrimSpace(raw)
		if raw == "" || seen[raw] {
			continue
		}
		seen[raw] = true
		rawIDs = append(rawIDs, raw)
	}
	if len(rawIDs) == 0 {
		return inbound.SourceAnalysisView{}, customerrors.Invalid("source_analysis_extractions_required", "at least one extraction id is required")
	}

	refs := make([]domainsourceanalysis.ExtractionRef, 0, len(rawIDs))
	for _, raw := range rawIDs {
		extraction, err := loadOwnedExtraction(ctx, u.sources, u.extractions, raw, in.Actor)
		if err != nil {
			return inbound.SourceAnalysisView{}, err
		}
		refs = append(refs, domainsourceanalysis.ExtractionRef{
			ExtractionID:  extraction.ID().String(),
			SourceID:      extraction.SourceID().String(),
			AssetChecksum: extraction.AssetChecksum(),
			ParserName:    extraction.ParserName(),
			ParserVersion: extraction.ParserVersion(),
		})
	}

	rawID, err := u.ids.NewID(ctx)
	if err != nil {
		return inbound.SourceAnalysisView{}, customerrors.Wrap(err, customerrors.KindInternal, "source_analysis_id_generation_failed", "source analysis id could not be made")
	}
	analysisID, err := domainsourceanalysis.NewID(rawID)
	if err != nil {
		return inbound.SourceAnalysisView{}, err
	}
	now := u.clock().UTC()
	analysis, err := domainsourceanalysis.NewAnalysis(
		analysisID,
		in.Actor.UserID,
		fingerprint(refs, PromptID, PromptVersion),
		PromptID,
		PromptVersion,
		refs,
		now,
	)
	if err != nil {
		return inbound.SourceAnalysisView{}, err
	}
	if err := u.analyses.Create(ctx, analysis); err != nil {
		return inbound.SourceAnalysisView{}, customerrors.Wrap(err, customerrors.KindInternal, "source_analysis_create_failed", "source analysis could not be created")
	}

	payload, err := EncodeAnalysisJob(analysis.ID().String())
	if err != nil {
		u.recordEnqueueFailure(ctx, analysis, err)
		return inbound.SourceAnalysisView{}, customerrors.Wrap(err, customerrors.KindInternal, "source_analysis_job_failed", "source analysis job could not be encoded")
	}
	if _, err := u.queue.Enqueue(ctx, AnalysisJobType, payload, "source_analysis:"+analysis.ID().String()); err != nil {
		u.recordEnqueueFailure(ctx, analysis, err)
		return inbound.SourceAnalysisView{}, customerrors.Wrap(err, customerrors.KindUnavailable, "source_analysis_enqueue_failed", "source analysis job could not be queued")
	}
	return analysisView(analysis), nil
}

// recordEnqueueFailure marks a just-created analysis as failed so it does not
// stay pending forever when the queue is unavailable.
func (u *Start) recordEnqueueFailure(ctx context.Context, analysis *domainsourceanalysis.Analysis, cause error) {
	reason := "could not enqueue analysis job: " + cause.Error()
	if err := analysis.Fail(reason, maxTime(u.clock().UTC(), analysis.CreatedAt())); err != nil {
		return
	}
	_ = u.analyses.Update(ctx, outbound.StoredSourceAnalysis{Analysis: analysis, Version: 1})
}
