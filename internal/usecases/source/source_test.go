package source_test

import (
	"context"
	"testing"
	"time"

	domainreferencesource "github.com/seplatform/backend/internal/domain/referencesource"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
	sourceuc "github.com/seplatform/backend/internal/usecases/source"
)

var testBase = time.Date(2026, time.December, 12, 10, 0, 0, 0, time.UTC)

type fakeRepo struct {
	sources    map[string]outbound.StoredReferenceSource
	createErr  error
	updateErr  error
	findErr    error
	listErr    error
	creates    int
	updates    int
	lastFilter outbound.ReferenceSourceFilter
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{sources: make(map[string]outbound.StoredReferenceSource)}
}

func (r *fakeRepo) Create(_ context.Context, source *domainreferencesource.ReferenceSource) error {
	if r.createErr != nil {
		return r.createErr
	}
	r.creates++
	r.sources[source.ID().String()] = outbound.StoredReferenceSource{Source: source, Version: 1}
	return nil
}

func (r *fakeRepo) Update(_ context.Context, stored outbound.StoredReferenceSource) error {
	if r.updateErr != nil {
		return r.updateErr
	}
	key := stored.Source.ID().String()
	current, ok := r.sources[key]
	if !ok {
		return outbound.ErrReferenceSourceNotFound
	}
	if current.Version != stored.Version {
		return outbound.ErrReferenceSourceConflict
	}
	r.updates++
	r.sources[key] = outbound.StoredReferenceSource{Source: stored.Source, Version: stored.Version + 1}
	return nil
}

func (r *fakeRepo) FindByID(_ context.Context, id domainreferencesource.ID) (outbound.StoredReferenceSource, error) {
	if r.findErr != nil {
		return outbound.StoredReferenceSource{}, r.findErr
	}
	stored, ok := r.sources[id.String()]
	if !ok {
		return outbound.StoredReferenceSource{}, outbound.ErrReferenceSourceNotFound
	}
	return stored, nil
}

func (r *fakeRepo) List(_ context.Context, filter outbound.ReferenceSourceFilter) ([]*domainreferencesource.ReferenceSource, int, error) {
	r.lastFilter = filter
	if r.listErr != nil {
		return nil, 0, r.listErr
	}
	items := make([]*domainreferencesource.ReferenceSource, 0, len(r.sources))
	for _, stored := range r.sources {
		items = append(items, stored.Source)
	}
	return items, len(items), nil
}

type fakeIDs struct {
	next string
	err  error
}

func (g *fakeIDs) NewID(context.Context) (string, error) {
	if g.err != nil {
		return "", g.err
	}
	if g.next == "" {
		return "generated", nil
	}
	return g.next, nil
}

func fixedClock() time.Time { return testBase }

func registerInput() inbound.RegisterReferenceSourceInput {
	return inbound.RegisterReferenceSourceInput{
		Title:               "A Reference",
		SourceType:          "textbook",
		Authors:             "Jane Doe",
		Edition:             "2nd",
		PublicationYear:     2022,
		Publisher:           "Example Press",
		URL:                 "https://example.com/reference",
		VersionLabel:        "v2",
		ISBN:                "978-3-16-148410-0",
		Language:            "en",
		AccessPolicy:        "licensed_internal",
		AllowProcessing:     true,
		AllowQuotation:      true,
		AllowRedistribution: false,
		MaxExcerptChars:     800,
		RightsHolder:        "Example Rights Holder",
		LicenseNote:         "Internal use only",
		OwnerID:             "owner-1",
	}
}

func TestRegisterSource(t *testing.T) {
	repo := newFakeRepo()
	uc := sourceuc.NewRegisterSource(repo, &fakeIDs{next: "src-1"}, fixedClock)

	view, err := uc.Register(context.Background(), registerInput())
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if repo.creates != 1 {
		t.Fatalf("creates = %d", repo.creates)
	}
	if view.ID != "src-1" || view.Title != "A Reference" || view.SourceType != "textbook" {
		t.Fatalf("view mismatch: %+v", view)
	}
	if view.AccessPolicy != "licensed_internal" || !view.AllowProcessing || !view.AllowQuotation || view.AllowRedistribution {
		t.Fatalf("policy view mismatch")
	}
	if view.MaxExcerptChars != 800 || view.Status != "active" {
		t.Fatalf("view mismatch")
	}
}

func TestRegisterSourceRejectsInvalidInput(t *testing.T) {
	repo := newFakeRepo()
	uc := sourceuc.NewRegisterSource(repo, &fakeIDs{next: "src-1"}, fixedClock)
	in := registerInput()
	in.Title = ""
	if _, err := uc.Register(context.Background(), in); err == nil {
		t.Fatal("expected invalid title error")
	}
	if repo.creates != 0 {
		t.Fatalf("creates = %d", repo.creates)
	}
}

func TestAddSourceAsset(t *testing.T) {
	repo := newFakeRepo()
	register := sourceuc.NewRegisterSource(repo, &fakeIDs{next: "src-1"}, fixedClock)
	if _, err := register.Register(context.Background(), registerInput()); err != nil {
		t.Fatalf("register: %v", err)
	}

	add := sourceuc.NewAddSourceAsset(repo, &fakeIDs{next: "asset-1"}, fixedClock)
	view, err := add.AddAsset(context.Background(), inbound.AddSourceAssetInput{
		SourceID:         "src-1",
		StorageKey:       "sources/reference.pdf",
		OriginalFilename: "reference.pdf",
		ContentType:      "application/pdf",
		SizeBytes:        2048,
		Checksum:         "checksum-1",
	})
	if err != nil {
		t.Fatalf("add asset: %v", err)
	}
	if len(view.Assets) != 1 || view.Assets[0].ID != "asset-1" {
		t.Fatalf("assets mismatch: %+v", view.Assets)
	}
	if view.Assets[0].Status != "active" || view.Assets[0].Checksum != "checksum-1" {
		t.Fatalf("asset view mismatch")
	}
	if repo.updates != 1 {
		t.Fatalf("updates = %d", repo.updates)
	}

	stored, err := repo.FindByID(context.Background(), mustSourceID(t, "src-1"))
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if stored.Version != 2 {
		t.Fatalf("version = %d", stored.Version)
	}

	supersede := sourceuc.NewSupersedeSourceAsset(repo, fixedClock)
	view, err = supersede.SupersedeAsset(context.Background(), inbound.SupersedeSourceAssetInput{SourceID: "src-1", AssetID: "asset-1"})
	if err != nil {
		t.Fatalf("supersede: %v", err)
	}
	if view.Assets[0].Status != "superseded" {
		t.Fatalf("asset status = %s", view.Assets[0].Status)
	}
}

func TestUpdateSource(t *testing.T) {
	repo := newFakeRepo()
	register := sourceuc.NewRegisterSource(repo, &fakeIDs{next: "src-1"}, fixedClock)
	if _, err := register.Register(context.Background(), registerInput()); err != nil {
		t.Fatalf("register: %v", err)
	}

	update := sourceuc.NewUpdateSource(repo, func() time.Time { return testBase.Add(time.Minute) })
	view, err := update.Update(context.Background(), inbound.UpdateReferenceSourceInput{
		SourceID:        "src-1",
		Title:           "Updated",
		SourceType:      "book",
		AccessPolicy:    "public",
		AllowProcessing: true,
		AllowQuotation:  false,
		RightsHolder:    "New holder",
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if view.Title != "Updated" || view.SourceType != "book" || view.AccessPolicy != "public" {
		t.Fatalf("view mismatch: %+v", view)
	}
	if view.AllowQuotation || view.MaxExcerptChars != 0 {
		t.Fatalf("quotation should be disabled")
	}
}

func TestArchiveSource(t *testing.T) {
	repo := newFakeRepo()
	register := sourceuc.NewRegisterSource(repo, &fakeIDs{next: "src-1"}, fixedClock)
	if _, err := register.Register(context.Background(), registerInput()); err != nil {
		t.Fatalf("register: %v", err)
	}

	archive := sourceuc.NewArchiveSource(repo, func() time.Time { return testBase.Add(time.Minute) })
	view, err := archive.Archive(context.Background(), inbound.ArchiveReferenceSourceInput{SourceID: "src-1"})
	if err != nil {
		t.Fatalf("archive: %v", err)
	}
	if view.Status != "archived" {
		t.Fatalf("status = %s", view.Status)
	}
}

func TestGetSourceMissing(t *testing.T) {
	repo := newFakeRepo()
	get := sourceuc.NewGetSource(repo)
	_, err := get.Get(context.Background(), inbound.GetReferenceSourceInput{SourceID: "missing"})
	if err == nil {
		t.Fatal("expected error")
	}
	if customerrors.CodeOf(err) != "reference_source_not_found" {
		t.Fatalf("code = %s", customerrors.CodeOf(err))
	}
	if customerrors.KindOf(err) != customerrors.KindNotFound {
		t.Fatalf("kind = %s", customerrors.KindOf(err))
	}
}

func TestListSourcesAppliesPaging(t *testing.T) {
	repo := newFakeRepo()
	list := sourceuc.NewListSources(repo)
	_, err := list.List(context.Background(), inbound.ListReferenceSourcesInput{Page: 2, PageSize: 500})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if repo.lastFilter.Limit != 100 {
		t.Fatalf("limit = %d, want 100", repo.lastFilter.Limit)
	}
	if repo.lastFilter.Offset != 100 {
		t.Fatalf("offset = %d, want 100", repo.lastFilter.Offset)
	}
}

func TestUpdateSourceConflict(t *testing.T) {
	repo := newFakeRepo()
	register := sourceuc.NewRegisterSource(repo, &fakeIDs{next: "src-1"}, fixedClock)
	if _, err := register.Register(context.Background(), registerInput()); err != nil {
		t.Fatalf("register: %v", err)
	}
	repo.updateErr = outbound.ErrReferenceSourceConflict
	update := sourceuc.NewUpdateSource(repo, func() time.Time { return testBase.Add(time.Minute) })
	_, err := update.Update(context.Background(), inbound.UpdateReferenceSourceInput{
		SourceID:     "src-1",
		Title:        "Updated",
		SourceType:   "book",
		AccessPolicy: "public",
	})
	if customerrors.CodeOf(err) != "reference_source_conflict" {
		t.Fatalf("error = %v", err)
	}
}

func mustSourceID(t *testing.T, raw string) domainreferencesource.ID {
	t.Helper()
	id, err := domainreferencesource.NewID(raw)
	if err != nil {
		t.Fatalf("id: %v", err)
	}
	return id
}
