package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/seplatform/backend/internal/adapters/outbound/postgres"
	domainsourceextraction "github.com/seplatform/backend/internal/domain/sourceextraction"
	"github.com/seplatform/backend/internal/ports/outbound"
)

func mustExtractionID(t *testing.T, raw string) domainsourceextraction.ID {
	t.Helper()
	id, err := domainsourceextraction.NewID(raw)
	if err != nil {
		t.Fatalf("extraction id %q: %v", raw, err)
	}
	return id
}

func mustExtractionSourceID(t *testing.T, raw string) domainsourceextraction.SourceID {
	t.Helper()
	id, err := domainsourceextraction.NewSourceID(raw)
	if err != nil {
		t.Fatalf("extraction source id %q: %v", raw, err)
	}
	return id
}

func mustExtractionAssetID(t *testing.T, raw string) domainsourceextraction.AssetID {
	t.Helper()
	id, err := domainsourceextraction.NewAssetID(raw)
	if err != nil {
		t.Fatalf("extraction asset id %q: %v", raw, err)
	}
	return id
}

func newPendingExtraction(t *testing.T, id string, number int) *domainsourceextraction.Extraction {
	t.Helper()
	at := testBase.Add(time.Duration(number) * time.Minute)
	extraction, err := domainsourceextraction.NewExtraction(
		mustExtractionID(t, id),
		mustExtractionSourceID(t, "src-1"),
		mustExtractionAssetID(t, "asset-1"),
		"checksum-1",
		number,
		at,
	)
	if err != nil {
		t.Fatalf("new extraction %q: %v", id, err)
	}
	return extraction
}

func newSucceededExtraction(t *testing.T, id string, number int) *domainsourceextraction.Extraction {
	t.Helper()
	at := testBase.Add(time.Duration(number) * time.Minute)
	extraction := newPendingExtraction(t, id, number)
	if err := extraction.MarkRunning(at.Add(time.Second)); err != nil {
		t.Fatalf("mark running %q: %v", id, err)
	}
	segments := []domainsourceextraction.Segment{
		newSegment(t, "seg-1", 1, "first"),
		newSegment(t, "seg-2", 2, "second"),
	}
	if err := extraction.Succeed(segments, "extractions/"+id+".json", "text", "1", at.Add(2*time.Second)); err != nil {
		t.Fatalf("succeed %q: %v", id, err)
	}
	return extraction
}

func newSegment(t *testing.T, id string, order int, preview string) domainsourceextraction.Segment {
	t.Helper()
	segment, err := domainsourceextraction.NewSegment(domainsourceextraction.SegmentInput{
		ID:             id,
		Kind:           domainsourceextraction.SegmentParagraph,
		ParagraphStart: order,
		ParagraphEnd:   order,
		CharStart:      (order - 1) * 10,
		CharEnd:        order * 10,
		Order:          order,
		TextHash:       "hash-" + id,
		Preview:        preview,
	})
	if err != nil {
		t.Fatalf("segment %q: %v", id, err)
	}
	return segment
}

func createExtractionSource(t *testing.T) {
	t.Helper()
	repo := postgres.NewReferenceSourceRepository(newTestPool(t))
	source := newSourceAggregate(t, "src-1", "A Reference", testBase)
	addSourceAsset(t, source, "asset-1", "checksum-1", testBase.Add(time.Minute))
	if err := repo.Create(context.Background(), source); err != nil {
		t.Fatalf("create source: %v", err)
	}
}

func TestSourceExtractionRepositoryCreateAndFind(t *testing.T) {
	pool := newTestPool(t)
	createExtractionSource(t)
	repo := postgres.NewSourceExtractionRepository(pool)
	ctx := context.Background()

	extraction := newSucceededExtraction(t, "ext-1", 1)
	if err := repo.Create(ctx, extraction); err != nil {
		t.Fatalf("create: %v", err)
	}

	stored, err := repo.FindByID(ctx, mustExtractionID(t, "ext-1"))
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if stored.Version != 1 {
		t.Fatalf("version = %d, want 1", stored.Version)
	}
	got := stored.Extraction
	if got.ID().String() != "ext-1" || got.SourceID().String() != "src-1" || got.AssetID().String() != "asset-1" {
		t.Fatalf("identity mismatch")
	}
	if got.AssetChecksum() != "checksum-1" || got.Number() != 1 {
		t.Fatalf("checksum/number mismatch")
	}
	if !got.IsSucceeded() || got.ParserName() != "text" || got.ParserVersion() != "1" {
		t.Fatalf("status/parser mismatch: %s %s %s", got.Status(), got.ParserName(), got.ParserVersion())
	}
	if got.ArtifactRef() != "extractions/ext-1.json" {
		t.Fatalf("artifact = %q", got.ArtifactRef())
	}
	if got.SegmentCount() != 2 {
		t.Fatalf("segments = %d", got.SegmentCount())
	}
	segments := got.Segments()
	if segments[0].ID() != "seg-1" || segments[1].ID() != "seg-2" {
		t.Fatalf("segment order = %s %s", segments[0].ID(), segments[1].ID())
	}
	if segments[0].Preview() != "first" || segments[1].Preview() != "second" {
		t.Fatalf("previews = %q %q", segments[0].Preview(), segments[1].Preview())
	}
	if !got.StartedAt().Equal(testBase.Add(time.Minute).Add(time.Second)) {
		t.Fatalf("started = %v", got.StartedAt())
	}
}

func TestSourceExtractionRepositoryFindMissing(t *testing.T) {
	pool := newTestPool(t)
	repo := postgres.NewSourceExtractionRepository(pool)
	if _, err := repo.FindByID(context.Background(), mustExtractionID(t, "missing")); !errors.Is(err, outbound.ErrSourceExtractionNotFound) {
		t.Fatalf("error = %v, want ErrSourceExtractionNotFound", err)
	}
}

func TestSourceExtractionRepositoryListBySource(t *testing.T) {
	pool := newTestPool(t)
	createExtractionSource(t)
	repo := postgres.NewSourceExtractionRepository(pool)
	ctx := context.Background()

	for i, id := range []string{"ext-1", "ext-2", "ext-3"} {
		if err := repo.Create(ctx, newPendingExtraction(t, id, i+1)); err != nil {
			t.Fatalf("create %s: %v", id, err)
		}
	}

	first, total, err := repo.ListBySource(ctx, mustExtractionSourceID(t, "src-1"), outbound.SourceExtractionFilter{Limit: 2, Offset: 0})
	if err != nil {
		t.Fatalf("list page 1: %v", err)
	}
	if total != 3 || len(first) != 2 {
		t.Fatalf("total=%d len=%d", total, len(first))
	}
	// Newest extraction number first.
	if first[0].ID().String() != "ext-3" || first[1].ID().String() != "ext-2" {
		t.Fatalf("page 1 order: %s %s", first[0].ID().String(), first[1].ID().String())
	}
	if first[0].SegmentCount() != 0 {
		t.Fatalf("segments on list item = %d", first[0].SegmentCount())
	}

	second, total, err := repo.ListBySource(ctx, mustExtractionSourceID(t, "src-1"), outbound.SourceExtractionFilter{Limit: 2, Offset: 2})
	if err != nil {
		t.Fatalf("list page 2: %v", err)
	}
	if total != 3 || len(second) != 1 || second[0].ID().String() != "ext-1" {
		t.Fatalf("page 2 unexpected total=%d len=%d", total, len(second))
	}
}

func TestSourceExtractionRepositoryNextNumber(t *testing.T) {
	pool := newTestPool(t)
	createExtractionSource(t)
	repo := postgres.NewSourceExtractionRepository(pool)
	ctx := context.Background()

	number, err := repo.NextNumber(ctx, mustExtractionSourceID(t, "src-1"))
	if err != nil || number != 1 {
		t.Fatalf("number = %d, err = %v", number, err)
	}
	if err := repo.Create(ctx, newSucceededExtraction(t, "ext-1", 1)); err != nil {
		t.Fatalf("create: %v", err)
	}
	number, err = repo.NextNumber(ctx, mustExtractionSourceID(t, "src-1"))
	if err != nil || number != 2 {
		t.Fatalf("number = %d, err = %v", number, err)
	}
}

func TestSourceExtractionRepositoryUpdateAndReload(t *testing.T) {
	pool := newTestPool(t)
	createExtractionSource(t)
	repo := postgres.NewSourceExtractionRepository(pool)
	ctx := context.Background()

	extraction := newPendingExtraction(t, "ext-1", 1)
	if err := repo.Create(ctx, extraction); err != nil {
		t.Fatalf("create: %v", err)
	}
	stored, err := repo.FindByID(ctx, mustExtractionID(t, "ext-1"))
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if stored.Version != 1 {
		t.Fatalf("version = %d", stored.Version)
	}

	at := testBase.Add(time.Minute)
	if err := stored.Extraction.MarkRunning(at.Add(time.Second)); err != nil {
		t.Fatalf("mark running: %v", err)
	}
	if err := repo.Update(ctx, stored); err != nil {
		t.Fatalf("update running: %v", err)
	}
	stored, err = repo.FindByID(ctx, mustExtractionID(t, "ext-1"))
	if err != nil {
		t.Fatalf("reload running: %v", err)
	}
	if stored.Version != 2 || !stored.Extraction.IsRunning() {
		t.Fatalf("version=%d status=%s", stored.Version, stored.Extraction.Status())
	}

	segments := []domainsourceextraction.Segment{newSegment(t, "seg-1", 1, "first")}
	if err := stored.Extraction.Succeed(segments, "extractions/ext-1.json", "text", "1", at.Add(2*time.Second)); err != nil {
		t.Fatalf("succeed: %v", err)
	}
	if err := repo.Update(ctx, stored); err != nil {
		t.Fatalf("update succeeded: %v", err)
	}
	stored, err = repo.FindByID(ctx, mustExtractionID(t, "ext-1"))
	if err != nil {
		t.Fatalf("reload succeeded: %v", err)
	}
	if stored.Version != 3 || !stored.Extraction.IsSucceeded() {
		t.Fatalf("version=%d status=%s", stored.Version, stored.Extraction.Status())
	}
	if stored.Extraction.SegmentCount() != 1 {
		t.Fatalf("segments = %d", stored.Extraction.SegmentCount())
	}
}

func TestSourceExtractionRepositoryRejectsStaleUpdate(t *testing.T) {
	pool := newTestPool(t)
	createExtractionSource(t)
	repo := postgres.NewSourceExtractionRepository(pool)
	ctx := context.Background()

	if err := repo.Create(ctx, newPendingExtraction(t, "ext-1", 1)); err != nil {
		t.Fatalf("create: %v", err)
	}
	first, err := repo.FindByID(ctx, mustExtractionID(t, "ext-1"))
	if err != nil {
		t.Fatalf("first load: %v", err)
	}
	second, err := repo.FindByID(ctx, mustExtractionID(t, "ext-1"))
	if err != nil {
		t.Fatalf("second load: %v", err)
	}

	at := testBase.Add(time.Minute)
	if err := first.Extraction.MarkRunning(at.Add(time.Second)); err != nil {
		t.Fatalf("first mark running: %v", err)
	}
	if err := repo.Update(ctx, first); err != nil {
		t.Fatalf("first save: %v", err)
	}
	if err := second.Extraction.MarkRunning(at.Add(2 * time.Second)); err != nil {
		t.Fatalf("second mark running: %v", err)
	}
	if err := repo.Update(ctx, second); !errors.Is(err, outbound.ErrSourceExtractionConflict) {
		t.Fatalf("error = %v, want ErrSourceExtractionConflict", err)
	}
}

func TestSourceExtractionRepositoryUpdateMissing(t *testing.T) {
	pool := newTestPool(t)
	repo := postgres.NewSourceExtractionRepository(pool)
	extraction := newSucceededExtraction(t, "ghost", 1)
	err := repo.Update(context.Background(), outbound.StoredSourceExtraction{Extraction: extraction, Version: 1})
	if !errors.Is(err, outbound.ErrSourceExtractionNotFound) {
		t.Fatalf("error = %v, want ErrSourceExtractionNotFound", err)
	}
}

func TestSourceExtractionRepositoryCreateRollsBackOnDuplicateID(t *testing.T) {
	pool := newTestPool(t)
	createExtractionSource(t)
	repo := postgres.NewSourceExtractionRepository(pool)
	ctx := context.Background()

	if err := repo.Create(ctx, newSucceededExtraction(t, "ext-1", 1)); err != nil {
		t.Fatalf("first create: %v", err)
	}
	if err := repo.Create(ctx, newSucceededExtraction(t, "ext-1", 2)); err == nil {
		t.Fatal("expected duplicate create error")
	}
	stored, err := repo.FindByID(ctx, mustExtractionID(t, "ext-1"))
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if stored.Extraction.Number() != 1 {
		t.Fatalf("number = %d, want the first row", stored.Extraction.Number())
	}
	if stored.Extraction.SegmentCount() != 2 {
		t.Fatalf("segments = %d, want the first row", stored.Extraction.SegmentCount())
	}
}

func TestSourceExtractionRepositoryRejectsDuplicateSuccessfulRun(t *testing.T) {
	pool := newTestPool(t)
	createExtractionSource(t)
	repo := postgres.NewSourceExtractionRepository(pool)
	ctx := context.Background()

	if err := repo.Create(ctx, newSucceededExtraction(t, "ext-1", 1)); err != nil {
		t.Fatalf("first create: %v", err)
	}
	// Same source, asset, checksum and parser, but a new attempt number: the
	// partial unique index refuses an equivalent successful run.
	if err := repo.Create(ctx, newSucceededExtraction(t, "ext-2", 2)); err == nil {
		t.Fatal("expected duplicate successful run error")
	}
	if _, err := repo.FindByID(ctx, mustExtractionID(t, "ext-2")); !errors.Is(err, outbound.ErrSourceExtractionNotFound) {
		t.Fatalf("error = %v, want ErrSourceExtractionNotFound", err)
	}
}
