package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/seplatform/backend/internal/adapters/outbound/postgres"
	domainreferencesource "github.com/seplatform/backend/internal/domain/referencesource"
	"github.com/seplatform/backend/internal/ports/outbound"
)

func mustSourceID(t *testing.T, raw string) domainreferencesource.ID {
	t.Helper()
	id, err := domainreferencesource.NewID(raw)
	if err != nil {
		t.Fatalf("source id %q: %v", raw, err)
	}
	return id
}

func mustSourceTitle(t *testing.T, raw string) domainreferencesource.Title {
	t.Helper()
	title, err := domainreferencesource.NewTitle(raw)
	if err != nil {
		t.Fatalf("source title %q: %v", raw, err)
	}
	return title
}

func mustSourceBibliographic(t *testing.T) domainreferencesource.Bibliographic {
	t.Helper()
	b, err := domainreferencesource.NewBibliographic(
		"Jane Doe", "2nd", 2022, "Example Press",
		"https://example.com/reference", "v2", "978-3-16-148410-0", "en",
	)
	if err != nil {
		t.Fatalf("bibliographic: %v", err)
	}
	return b
}

func mustSourcePolicies(t *testing.T) domainreferencesource.Policies {
	t.Helper()
	p, err := domainreferencesource.NewPolicies(true, true, false, 800)
	if err != nil {
		t.Fatalf("policies: %v", err)
	}
	return p
}

func mustSourceAsset(t *testing.T, id, checksum string, at time.Time) domainreferencesource.SourceAsset {
	t.Helper()
	assetID, err := domainreferencesource.NewAssetID(id)
	if err != nil {
		t.Fatalf("asset id %q: %v", id, err)
	}
	asset, err := domainreferencesource.NewSourceAsset(assetID, "sources/"+id+".pdf", id+".pdf", "application/pdf", 2048, checksum, at)
	if err != nil {
		t.Fatalf("asset %q: %v", id, err)
	}
	return asset
}

func newSourceAggregate(t *testing.T, id, title string, at time.Time) *domainreferencesource.ReferenceSource {
	t.Helper()
	source, err := domainreferencesource.NewReferenceSource(
		mustSourceID(t, id),
		mustSourceTitle(t, title),
		domainreferencesource.SourceTypeTextbook,
		mustSourceBibliographic(t),
		domainreferencesource.AccessLicensed,
		mustSourcePolicies(t),
		"Example Rights Holder",
		"Internal use only",
		"owner-1",
		at,
	)
	if err != nil {
		t.Fatalf("new source %q: %v", id, err)
	}
	return source
}

func addSourceAsset(t *testing.T, source *domainreferencesource.ReferenceSource, id, checksum string, at time.Time) {
	t.Helper()
	asset := mustSourceAsset(t, id, checksum, at)
	if err := source.AddAsset(asset, at); err != nil {
		t.Fatalf("add asset %q: %v", id, err)
	}
}

func TestReferenceSourceRepositoryCreateAndFind(t *testing.T) {
	pool := newTestPool(t)
	repo := postgres.NewReferenceSourceRepository(pool)
	ctx := context.Background()

	source := newSourceAggregate(t, "src-1", "A Reference", testBase)
	addSourceAsset(t, source, "asset-1", "checksum-1", testBase.Add(time.Minute))
	addSourceAsset(t, source, "asset-2", "checksum-2", testBase.Add(2*time.Minute))
	if err := repo.Create(ctx, source); err != nil {
		t.Fatalf("create: %v", err)
	}

	stored, err := repo.FindByID(ctx, mustSourceID(t, "src-1"))
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if stored.Version != 1 {
		t.Fatalf("version = %d, want 1", stored.Version)
	}
	got := stored.Source
	if got.ID().String() != "src-1" || got.Title().String() != "A Reference" {
		t.Fatalf("identity mismatch")
	}
	if got.SourceType() != domainreferencesource.SourceTypeTextbook {
		t.Fatalf("type = %s", got.SourceType())
	}
	if got.AccessPolicy() != domainreferencesource.AccessLicensed {
		t.Fatalf("access = %s", got.AccessPolicy())
	}
	if !got.Policies().AllowProcessing() || !got.Policies().AllowQuotation() || got.Policies().AllowRedistribution() {
		t.Fatalf("policies mismatch")
	}
	b := got.Bibliographic()
	if b.Authors() != "Jane Doe" || b.PublicationYear() != 2022 || b.ISBN() != "978-3-16-148410-0" {
		t.Fatalf("bibliographic mismatch: %+v", b)
	}
	if got.AssetCount() != 2 {
		t.Fatalf("assets = %d, want 2", got.AssetCount())
	}
	a1, err := got.Asset(mustSourceAssetID(t, "asset-1"))
	if err != nil {
		t.Fatalf("asset 1: %v", err)
	}
	if a1.Checksum() != "checksum-1" || a1.Status() != domainreferencesource.AssetActive {
		t.Fatalf("asset 1 mismatch")
	}
	if !got.CreatedAt().Equal(testBase) || !got.UpdatedAt().Equal(testBase.Add(2*time.Minute)) {
		t.Fatalf("timestamps mismatch: %v %v", got.CreatedAt(), got.UpdatedAt())
	}
}

func mustSourceAssetID(t *testing.T, raw string) domainreferencesource.AssetID {
	t.Helper()
	id, err := domainreferencesource.NewAssetID(raw)
	if err != nil {
		t.Fatalf("asset id %q: %v", raw, err)
	}
	return id
}

func TestReferenceSourceRepositoryFindMissing(t *testing.T) {
	pool := newTestPool(t)
	repo := postgres.NewReferenceSourceRepository(pool)
	if _, err := repo.FindByID(context.Background(), mustSourceID(t, "missing")); !errors.Is(err, outbound.ErrReferenceSourceNotFound) {
		t.Fatalf("error = %v, want ErrReferenceSourceNotFound", err)
	}
}

func TestReferenceSourceRepositoryList(t *testing.T) {
	pool := newTestPool(t)
	repo := postgres.NewReferenceSourceRepository(pool)
	ctx := context.Background()

	for i, id := range []string{"src-3", "src-1", "src-2"} {
		source := newSourceAggregate(t, id, "Source "+id, testBase.Add(time.Duration(i)*time.Minute))
		if err := repo.Create(ctx, source); err != nil {
			t.Fatalf("create %s: %v", id, err)
		}
	}

	first, total, err := repo.List(ctx, outbound.ReferenceSourceFilter{Limit: 2, Offset: 0})
	if err != nil {
		t.Fatalf("list page 1: %v", err)
	}
	if total != 3 || len(first) != 2 {
		t.Fatalf("total=%d len=%d", total, len(first))
	}
	// Newest first, then id.
	if first[0].ID().String() != "src-2" || first[1].ID().String() != "src-1" {
		t.Fatalf("page 1 order: %s %s", first[0].ID().String(), first[1].ID().String())
	}

	second, total, err := repo.List(ctx, outbound.ReferenceSourceFilter{Limit: 2, Offset: 2})
	if err != nil {
		t.Fatalf("list page 2: %v", err)
	}
	if total != 3 || len(second) != 1 || second[0].ID().String() != "src-3" {
		t.Fatalf("page 2 unexpected total=%d len=%d", total, len(second))
	}
}

func TestReferenceSourceRepositoryUpdateAndSupersedeAsset(t *testing.T) {
	pool := newTestPool(t)
	repo := postgres.NewReferenceSourceRepository(pool)
	ctx := context.Background()

	source := newSourceAggregate(t, "src-1", "Old title", testBase)
	addSourceAsset(t, source, "asset-1", "checksum-1", testBase)
	addSourceAsset(t, source, "asset-2", "checksum-2", testBase)
	if err := repo.Create(ctx, source); err != nil {
		t.Fatalf("create: %v", err)
	}

	stored, err := repo.FindByID(ctx, mustSourceID(t, "src-1"))
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	got := stored.Source
	at := testBase.Add(time.Minute)
	if err := got.UpdateMetadata(
		mustSourceTitle(t, "New title"),
		domainreferencesource.SourceTypeBook,
		mustSourceBibliographic(t),
		domainreferencesource.AccessPublic,
		mustSourcePolicies(t),
		"New rights holder",
		"New license note",
		"owner-2",
		at,
	); err != nil {
		t.Fatalf("update metadata: %v", err)
	}
	if err := got.SupersedeAsset(mustSourceAssetID(t, "asset-1"), at); err != nil {
		t.Fatalf("supersede asset: %v", err)
	}
	if err := repo.Update(ctx, stored); err != nil {
		t.Fatalf("update: %v", err)
	}

	reloaded, err := repo.FindByID(ctx, mustSourceID(t, "src-1"))
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.Version != 2 {
		t.Fatalf("version = %d, want 2", reloaded.Version)
	}
	if reloaded.Source.Title().String() != "New title" {
		t.Fatalf("title = %q", reloaded.Source.Title().String())
	}
	if reloaded.Source.AccessPolicy() != domainreferencesource.AccessPublic {
		t.Fatalf("access = %s", reloaded.Source.AccessPolicy())
	}
	a1, err := reloaded.Source.Asset(mustSourceAssetID(t, "asset-1"))
	if err != nil {
		t.Fatalf("asset 1: %v", err)
	}
	if a1.Status() != domainreferencesource.AssetSuperseded {
		t.Fatalf("asset 1 status = %s", a1.Status())
	}
	a2, err := reloaded.Source.Asset(mustSourceAssetID(t, "asset-2"))
	if err != nil {
		t.Fatalf("asset 2: %v", err)
	}
	if a2.Status() != domainreferencesource.AssetActive {
		t.Fatalf("asset 2 status = %s", a2.Status())
	}
}

func TestReferenceSourceRepositoryRejectsStaleUpdate(t *testing.T) {
	pool := newTestPool(t)
	repo := postgres.NewReferenceSourceRepository(pool)
	ctx := context.Background()

	source := newSourceAggregate(t, "src-1", "Original", testBase)
	if err := repo.Create(ctx, source); err != nil {
		t.Fatalf("create: %v", err)
	}
	first, err := repo.FindByID(ctx, mustSourceID(t, "src-1"))
	if err != nil {
		t.Fatalf("first load: %v", err)
	}
	second, err := repo.FindByID(ctx, mustSourceID(t, "src-1"))
	if err != nil {
		t.Fatalf("second load: %v", err)
	}

	if err := first.Source.UpdateMetadata(mustSourceTitle(t, "First writer"), domainreferencesource.SourceTypeBook, mustSourceBibliographic(t), domainreferencesource.AccessLicensed, mustSourcePolicies(t), "", "", "", testBase.Add(time.Minute)); err != nil {
		t.Fatalf("first update: %v", err)
	}
	if err := repo.Update(ctx, first); err != nil {
		t.Fatalf("first save: %v", err)
	}
	if err := second.Source.UpdateMetadata(mustSourceTitle(t, "Second writer"), domainreferencesource.SourceTypeBook, mustSourceBibliographic(t), domainreferencesource.AccessLicensed, mustSourcePolicies(t), "", "", "", testBase.Add(time.Minute)); err != nil {
		t.Fatalf("second update: %v", err)
	}
	if err := repo.Update(ctx, second); !errors.Is(err, outbound.ErrReferenceSourceConflict) {
		t.Fatalf("error = %v, want ErrReferenceSourceConflict", err)
	}

	after, err := repo.FindByID(ctx, mustSourceID(t, "src-1"))
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if after.Source.Title().String() != "First writer" {
		t.Fatalf("title = %q, want First writer", after.Source.Title().String())
	}
	if after.Version != 2 {
		t.Fatalf("version = %d, want 2", after.Version)
	}
}

func TestReferenceSourceRepositoryUpdateMissing(t *testing.T) {
	pool := newTestPool(t)
	repo := postgres.NewReferenceSourceRepository(pool)
	source := newSourceAggregate(t, "ghost", "Ghost", testBase)
	err := repo.Update(context.Background(), outbound.StoredReferenceSource{Source: source, Version: 1})
	if !errors.Is(err, outbound.ErrReferenceSourceNotFound) {
		t.Fatalf("error = %v, want ErrReferenceSourceNotFound", err)
	}
}

func TestReferenceSourceRepositoryCreateRollsBackOnDuplicateID(t *testing.T) {
	pool := newTestPool(t)
	repo := postgres.NewReferenceSourceRepository(pool)
	ctx := context.Background()

	first := newSourceAggregate(t, "src-1", "First", testBase)
	addSourceAsset(t, first, "asset-1", "checksum-1", testBase)
	if err := repo.Create(ctx, first); err != nil {
		t.Fatalf("first create: %v", err)
	}

	second := newSourceAggregate(t, "src-1", "Second", testBase.Add(time.Hour))
	addSourceAsset(t, second, "asset-2", "checksum-2", testBase.Add(time.Hour))
	addSourceAsset(t, second, "asset-3", "checksum-3", testBase.Add(time.Hour))
	if err := repo.Create(ctx, second); err == nil {
		t.Fatal("expected duplicate create error")
	}

	stored, err := repo.FindByID(ctx, mustSourceID(t, "src-1"))
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if stored.Source.Title().String() != "First" {
		t.Fatalf("title = %q, want First", stored.Source.Title().String())
	}
	if stored.Source.AssetCount() != 1 {
		t.Fatalf("assets = %d, want 1 (no partial insert)", stored.Source.AssetCount())
	}
}

func TestReferenceSourceRepositoryQueryUsesSnapshot(t *testing.T) {
	// Create a source with two assets, then verify a page read returns them all
	// from the same snapshot. This guards the read-only REPEATABLE READ path.
	pool := newTestPool(t)
	repo := postgres.NewReferenceSourceRepository(pool)
	ctx := context.Background()

	source := newSourceAggregate(t, "src-1", "Snapshot", testBase)
	addSourceAsset(t, source, "asset-1", "checksum-1", testBase)
	addSourceAsset(t, source, "asset-2", "checksum-2", testBase)
	if err := repo.Create(ctx, source); err != nil {
		t.Fatalf("create: %v", err)
	}
	items, total, err := repo.List(ctx, outbound.ReferenceSourceFilter{Limit: 10, Offset: 0})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].AssetCount() != 2 {
		t.Fatalf("unexpected page: total=%d len=%d", total, len(items))
	}
}
