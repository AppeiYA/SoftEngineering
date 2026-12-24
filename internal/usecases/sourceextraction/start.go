package sourceextraction

import (
	"context"
	"errors"
	"fmt"
	"time"

	domainreferencesource "github.com/seplatform/backend/internal/domain/referencesource"
	domainsourceextraction "github.com/seplatform/backend/internal/domain/sourceextraction"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

// Start records a pending extraction for one active asset and enqueues the
// processing job. It does not parse the document itself.
type Start struct {
	sources     outbound.ReferenceSourceRepository
	extractions outbound.SourceExtractionRepository
	ids         outbound.IDGenerator
	queue       outbound.JobQueue
	clock       func() time.Time
}

var _ inbound.SourceExtractionStarter = (*Start)(nil)

// NewStart builds the use case.
func NewStart(
	sources outbound.ReferenceSourceRepository,
	extractions outbound.SourceExtractionRepository,
	ids outbound.IDGenerator,
	queue outbound.JobQueue,
	clock func() time.Time,
) *Start {
	return &Start{sources: sources, extractions: extractions, ids: ids, queue: queue, clock: clock}
}

// Start validates the source and asset, creates a pending extraction and
// enqueues it. The extraction number orders attempts of the same source.
func (u *Start) Start(ctx context.Context, in inbound.StartSourceExtractionInput) (inbound.SourceExtractionView, error) {
	sourceID, err := domainreferencesource.NewID(in.SourceID)
	if err != nil {
		return inbound.SourceExtractionView{}, err
	}
	assetID, err := domainreferencesource.NewAssetID(in.AssetID)
	if err != nil {
		return inbound.SourceExtractionView{}, err
	}

	stored, err := u.sources.FindByID(ctx, sourceID)
	if err != nil {
		if errors.Is(err, outbound.ErrReferenceSourceNotFound) {
			return inbound.SourceExtractionView{}, customerrors.NotFound("reference_source_not_found", "reference source was not found")
		}
		return inbound.SourceExtractionView{}, customerrors.Wrap(err, customerrors.KindInternal, "reference_source_load_failed", "reference source could not be loaded")
	}
	if stored.Source == nil {
		return inbound.SourceExtractionView{}, customerrors.NotFound("reference_source_not_found", "reference source was not found")
	}
	source := stored.Source
	// Only the owner may start an extraction. Another owner's source is
	// reported as not found.
	if source.OwnerID() == "" || source.OwnerID() != in.Actor.UserID {
		return inbound.SourceExtractionView{}, customerrors.NotFound("reference_source_not_found", "reference source was not found")
	}
	if source.IsArchived() {
		return inbound.SourceExtractionView{}, customerrors.Conflict("reference_source_archived", "an archived reference source cannot be extracted")
	}
	if !source.Policies().AllowProcessing() {
		return inbound.SourceExtractionView{}, customerrors.Conflict("reference_source_processing_not_allowed", "this reference source does not allow processing")
	}
	asset, err := source.Asset(assetID)
	if err != nil {
		return inbound.SourceExtractionView{}, err
	}
	if !asset.IsActive() {
		return inbound.SourceExtractionView{}, customerrors.Conflict("reference_asset_not_active", "only an active source asset can be extracted")
	}

	domainSourceID, err := domainsourceextraction.NewSourceID(sourceID.String())
	if err != nil {
		return inbound.SourceExtractionView{}, err
	}
	number, err := u.extractions.NextNumber(ctx, domainSourceID)
	if err != nil {
		return inbound.SourceExtractionView{}, customerrors.Wrap(err, customerrors.KindInternal, "source_extraction_number_failed", "the next extraction number could not be made")
	}
	rawID, err := u.ids.NewID(ctx)
	if err != nil {
		return inbound.SourceExtractionView{}, customerrors.Wrap(err, customerrors.KindInternal, "source_extraction_id_generation_failed", "source extraction id could not be made")
	}
	extractionID, err := domainsourceextraction.NewID(rawID)
	if err != nil {
		return inbound.SourceExtractionView{}, err
	}
	domainAssetID, err := domainsourceextraction.NewAssetID(assetID.String())
	if err != nil {
		return inbound.SourceExtractionView{}, err
	}

	extraction, err := domainsourceextraction.NewExtraction(
		extractionID,
		domainSourceID,
		domainAssetID,
		asset.Checksum(),
		number,
		u.clock().UTC(),
	)
	if err != nil {
		return inbound.SourceExtractionView{}, err
	}
	if err := u.extractions.Create(ctx, extraction); err != nil {
		return inbound.SourceExtractionView{}, customerrors.Wrap(err, customerrors.KindInternal, "source_extraction_create_failed", "source extraction could not be created")
	}

	payload, err := encodeExtractionJob(extraction.ID().String())
	if err != nil {
		u.recordEnqueueFailure(ctx, extraction, err)
		return inbound.SourceExtractionView{}, customerrors.Wrap(err, customerrors.KindInternal, "source_extraction_job_failed", "source extraction job could not be encoded")
	}
	if _, err := u.queue.Enqueue(ctx, ExtractionJobType, payload, "source_extraction:"+extraction.ID().String()); err != nil {
		u.recordEnqueueFailure(ctx, extraction, err)
		return inbound.SourceExtractionView{}, customerrors.Wrap(err, customerrors.KindUnavailable, "source_extraction_enqueue_failed", "source extraction job could not be queued")
	}
	return extractionView(extraction, false), nil
}

// recordEnqueueFailure marks a just-created extraction as failed so it does not
// stay pending forever when the queue is unavailable. If the update also
// fails, the original cause is still reported to the caller.
func (u *Start) recordEnqueueFailure(ctx context.Context, extraction *domainsourceextraction.Extraction, cause error) {
	reason := fmt.Sprintf("could not enqueue extraction job: %v", cause)
	if err := extraction.Fail(reason, u.clock().UTC()); err != nil {
		return
	}
	_ = u.extractions.Update(ctx, outbound.StoredSourceExtraction{Extraction: extraction, Version: 1})
}
