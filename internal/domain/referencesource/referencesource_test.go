package referencesource

import (
	"testing"
	"time"

	"github.com/seplatform/backend/internal/shared/customerrors"
)

var testNow = time.Date(2026, time.December, 12, 10, 0, 0, 0, time.UTC)

func mustID(t *testing.T, raw string) ID {
	t.Helper()
	id, err := NewID(raw)
	if err != nil {
		t.Fatalf("id %q: %v", raw, err)
	}
	return id
}

func mustTitle(t *testing.T, raw string) Title {
	t.Helper()
	title, err := NewTitle(raw)
	if err != nil {
		t.Fatalf("title %q: %v", raw, err)
	}
	return title
}

func mustBibliographic(t *testing.T) Bibliographic {
	t.Helper()
	b, err := NewBibliographic("Jane Doe", "2nd", 2022, "Example Press", "https://example.com/book", "v2", "978-3-16-148410-0", "en")
	if err != nil {
		t.Fatalf("bibliographic: %v", err)
	}
	return b
}

func mustPolicies(t *testing.T) Policies {
	t.Helper()
	p, err := NewPolicies(true, true, false, 800)
	if err != nil {
		t.Fatalf("policies: %v", err)
	}
	return p
}

func newSource(t *testing.T) *ReferenceSource {
	t.Helper()
	s, err := NewReferenceSource(
		mustID(t, "src-1"),
		mustTitle(t, "A Reference"),
		SourceTypeTextbook,
		mustBibliographic(t),
		AccessLicensed,
		mustPolicies(t),
		"Example Rights Holder",
		"Internal use only",
		"owner-1",
		testNow,
	)
	if err != nil {
		t.Fatalf("new source: %v", err)
	}
	return s
}

func mustAsset(t *testing.T, id, checksum string, at time.Time) SourceAsset {
	t.Helper()
	assetID, err := NewAssetID(id)
	if err != nil {
		t.Fatalf("asset id: %v", err)
	}
	asset, err := NewSourceAsset(assetID, "sources/"+id+".pdf", id+".pdf", "application/pdf", 1024, checksum, at)
	if err != nil {
		t.Fatalf("asset: %v", err)
	}
	return asset
}

func TestNewReferenceSource(t *testing.T) {
	s := newSource(t)
	if s.ID().String() != "src-1" || s.Title().String() != "A Reference" {
		t.Fatalf("identity mismatch")
	}
	if s.Status() != StatusActive || s.IsArchived() {
		t.Fatalf("status = %s", s.Status())
	}
	if s.AccessPolicy() != AccessLicensed {
		t.Fatalf("access = %s", s.AccessPolicy())
	}
	if !s.Policies().AllowProcessing() || !s.Policies().AllowQuotation() || s.Policies().AllowRedistribution() {
		t.Fatalf("policies mismatch")
	}
	if s.AssetCount() != 0 {
		t.Fatalf("asset count = %d", s.AssetCount())
	}
	if !s.CreatedAt().Equal(testNow) || !s.UpdatedAt().Equal(testNow) {
		t.Fatalf("timestamps mismatch")
	}
}

func TestReferenceSourceMultipleAssets(t *testing.T) {
	s := newSource(t)
	a1 := mustAsset(t, "asset-1", "checksum-1", testNow.Add(time.Minute))
	if err := s.AddAsset(a1, testNow.Add(time.Minute)); err != nil {
		t.Fatalf("add first asset: %v", err)
	}
	a2 := mustAsset(t, "asset-2", "checksum-2", testNow.Add(2*time.Minute))
	if err := s.AddAsset(a2, testNow.Add(2*time.Minute)); err != nil {
		t.Fatalf("add second asset: %v", err)
	}
	if s.AssetCount() != 2 {
		t.Fatalf("asset count = %d", s.AssetCount())
	}
	got, err := s.Asset(a1.ID())
	if err != nil || got.ID().String() != "asset-1" {
		t.Fatalf("asset lookup: %v", err)
	}

	if err := s.SupersedeAsset(a1.ID(), testNow.Add(3*time.Minute)); err != nil {
		t.Fatalf("supersede asset: %v", err)
	}
	superseded, err := s.Asset(a1.ID())
	if err != nil {
		t.Fatalf("reload asset: %v", err)
	}
	if superseded.Status() != AssetSuperseded {
		t.Fatalf("status = %s", superseded.Status())
	}
	if err := s.SupersedeAsset(a1.ID(), testNow.Add(4*time.Minute)); err != nil {
		t.Fatalf("supersede twice should be a no-op: %v", err)
	}
}

func TestReferenceSourceRejectsDuplicateAssets(t *testing.T) {
	s := newSource(t)
	a := mustAsset(t, "asset-1", "checksum-1", testNow.Add(time.Minute))
	if err := s.AddAsset(a, testNow.Add(time.Minute)); err != nil {
		t.Fatalf("add asset: %v", err)
	}
	duplicateID := mustAsset(t, "asset-1", "checksum-2", testNow.Add(2*time.Minute))
	if err := s.AddAsset(duplicateID, testNow.Add(2*time.Minute)); customerrors.CodeOf(err) != "reference_asset_already_exists" {
		t.Fatalf("duplicate id error = %v", err)
	}
	duplicateChecksum := mustAsset(t, "asset-2", "checksum-1", testNow.Add(2*time.Minute))
	if err := s.AddAsset(duplicateChecksum, testNow.Add(2*time.Minute)); customerrors.CodeOf(err) != "reference_asset_checksum_duplicate" {
		t.Fatalf("duplicate checksum error = %v", err)
	}
}

func TestReferenceSourceArchive(t *testing.T) {
	s := newSource(t)
	if err := s.Archive(testNow.Add(time.Minute)); err != nil {
		t.Fatalf("archive: %v", err)
	}
	if !s.IsArchived() {
		t.Fatalf("expected archived")
	}
	if err := s.Archive(testNow.Add(2 * time.Minute)); err != nil {
		t.Fatalf("archive twice: %v", err)
	}
	asset := mustAsset(t, "asset-1", "checksum-1", testNow.Add(2*time.Minute))
	if err := s.AddAsset(asset, testNow.Add(2*time.Minute)); err == nil {
		t.Fatalf("expected archived source to reject new assets")
	}
	if err := s.UpdateMetadata(mustTitle(t, "Other"), SourceTypeBook, mustBibliographic(t), AccessPublic, mustPolicies(t), "", "", "", testNow.Add(2*time.Minute)); err == nil {
		t.Fatalf("expected archived source to reject edits")
	}
}

func TestReferenceSourceRestoreValidatesAssets(t *testing.T) {
	s := newSource(t)
	a1 := mustAsset(t, "asset-1", "checksum-1", testNow.Add(time.Minute))
	a2 := mustAsset(t, "asset-2", "checksum-1", testNow.Add(time.Minute))
	_, err := RestoreReferenceSource(
		s.ID(), s.Title(), s.SourceType(), s.Bibliographic(), s.AccessPolicy(), s.Policies(),
		s.RightsHolder(), s.LicenseNote(), s.OwnerID(), s.Status(),
		[]SourceAsset{a1, a2}, s.CreatedAt(), testNow.Add(2*time.Minute),
	)
	if err == nil {
		t.Fatalf("expected duplicate checksum to fail restore")
	}
}

func TestReferenceSourceValidatesPolicies(t *testing.T) {
	if _, err := NewPolicies(true, true, false, 0); err == nil {
		t.Fatalf("expected quotation without limit to fail")
	}
	if _, err := NewPolicies(true, false, false, 10); err == nil {
		t.Fatalf("expected non-quotable source with limit to fail")
	}
	if _, err := NewPolicies(true, true, false, maxExcerptCharsLimitValue+1); err == nil {
		t.Fatalf("expected excessive limit to fail")
	}
}
