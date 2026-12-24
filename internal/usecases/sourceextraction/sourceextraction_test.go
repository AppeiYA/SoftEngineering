package sourceextraction_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	domainreferencesource "github.com/seplatform/backend/internal/domain/referencesource"
	domainsourceextraction "github.com/seplatform/backend/internal/domain/sourceextraction"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
	sourceextractionuc "github.com/seplatform/backend/internal/usecases/sourceextraction"
)

var testBase = time.Date(2026, time.December, 12, 10, 0, 0, 0, time.UTC)

// testActor owns the source that every test fixture builds.
var testActor = inbound.Identity{UserID: "owner-1"}

// otherActor is a second author who must never reach the first author's data.
var otherActor = inbound.Identity{UserID: "owner-2"}

type fakeSourceRepo struct {
	sources map[string]outbound.StoredReferenceSource
	err     error
}

func newFakeSourceRepo() *fakeSourceRepo {
	return &fakeSourceRepo{sources: make(map[string]outbound.StoredReferenceSource)}
}

func (r *fakeSourceRepo) put(source *domainreferencesource.ReferenceSource) {
	r.sources[source.ID().String()] = outbound.StoredReferenceSource{Source: source, Version: 1}
}

func (r *fakeSourceRepo) Create(_ context.Context, source *domainreferencesource.ReferenceSource) error {
	r.put(source)
	return nil
}

func (r *fakeSourceRepo) Update(_ context.Context, stored outbound.StoredReferenceSource) error {
	r.sources[stored.Source.ID().String()] = stored
	return nil
}

func (r *fakeSourceRepo) FindByID(_ context.Context, id domainreferencesource.ID) (outbound.StoredReferenceSource, error) {
	if r.err != nil {
		return outbound.StoredReferenceSource{}, r.err
	}
	stored, ok := r.sources[id.String()]
	if !ok {
		return outbound.StoredReferenceSource{}, outbound.ErrReferenceSourceNotFound
	}
	return stored, nil
}

func (r *fakeSourceRepo) List(_ context.Context, _ outbound.ReferenceSourceFilter) ([]*domainreferencesource.ReferenceSource, int, error) {
	items := make([]*domainreferencesource.ReferenceSource, 0, len(r.sources))
	for _, stored := range r.sources {
		items = append(items, stored.Source)
	}
	return items, len(items), nil
}

type fakeExtractionRepo struct {
	items      map[string]outbound.StoredSourceExtraction
	createErr  error
	updateErr  error
	findErr    error
	listErr    error
	lastFilter outbound.SourceExtractionFilter
	lastSource domainsourceextraction.SourceID
}

func newFakeExtractionRepo() *fakeExtractionRepo {
	return &fakeExtractionRepo{items: make(map[string]outbound.StoredSourceExtraction)}
}

func (r *fakeExtractionRepo) put(extraction *domainsourceextraction.Extraction) {
	r.items[extraction.ID().String()] = outbound.StoredSourceExtraction{Extraction: extraction, Version: 1}
}

func (r *fakeExtractionRepo) Create(_ context.Context, extraction *domainsourceextraction.Extraction) error {
	if r.createErr != nil {
		return r.createErr
	}
	if _, ok := r.items[extraction.ID().String()]; ok {
		return errors.New("duplicate extraction")
	}
	r.put(extraction)
	return nil
}

func (r *fakeExtractionRepo) Update(_ context.Context, stored outbound.StoredSourceExtraction) error {
	if r.updateErr != nil {
		return r.updateErr
	}
	key := stored.Extraction.ID().String()
	current, ok := r.items[key]
	if !ok {
		return outbound.ErrSourceExtractionNotFound
	}
	if current.Version != stored.Version {
		return outbound.ErrSourceExtractionConflict
	}
	r.items[key] = outbound.StoredSourceExtraction{Extraction: stored.Extraction, Version: current.Version + 1}
	return nil
}

func (r *fakeExtractionRepo) FindByID(_ context.Context, id domainsourceextraction.ID) (outbound.StoredSourceExtraction, error) {
	if r.findErr != nil {
		return outbound.StoredSourceExtraction{}, r.findErr
	}
	stored, ok := r.items[id.String()]
	if !ok {
		return outbound.StoredSourceExtraction{}, outbound.ErrSourceExtractionNotFound
	}
	return stored, nil
}

func (r *fakeExtractionRepo) ListBySource(_ context.Context, sourceID domainsourceextraction.SourceID, filter outbound.SourceExtractionFilter) ([]*domainsourceextraction.Extraction, int, error) {
	r.lastSource = sourceID
	r.lastFilter = filter
	if r.listErr != nil {
		return nil, 0, r.listErr
	}
	items := make([]*domainsourceextraction.Extraction, 0, len(r.items))
	for _, stored := range r.items {
		if stored.Extraction.SourceID().String() == sourceID.String() {
			items = append(items, stored.Extraction)
		}
	}
	return items, len(items), nil
}

func (r *fakeExtractionRepo) NextNumber(_ context.Context, sourceID domainsourceextraction.SourceID) (int, error) {
	max := 0
	for _, stored := range r.items {
		if stored.Extraction.SourceID().String() == sourceID.String() && stored.Extraction.Number() > max {
			max = stored.Extraction.Number()
		}
	}
	return max + 1, nil
}

type enqueuedJob struct {
	jobType string
	payload []byte
	key     string
}

type fakeQueue struct {
	enqueued    []enqueuedJob
	enqueueErr  error
	claimJobs   []outbound.Job
	claimErr    error
	completed   []string
	failed      map[string]string
	completeErr error
	failErr     error
}

func newFakeQueue() *fakeQueue {
	return &fakeQueue{failed: make(map[string]string)}
}

func (q *fakeQueue) Enqueue(_ context.Context, jobType string, payload []byte, idempotencyKey string) (string, error) {
	if q.enqueueErr != nil {
		return "", q.enqueueErr
	}
	q.enqueued = append(q.enqueued, enqueuedJob{jobType: jobType, payload: payload, key: idempotencyKey})
	return fmt.Sprintf("job-%d", len(q.enqueued)), nil
}

func (q *fakeQueue) Claim(_ context.Context, _ string, _ time.Duration) (outbound.Job, bool, error) {
	if q.claimErr != nil {
		return outbound.Job{}, false, q.claimErr
	}
	if len(q.claimJobs) == 0 {
		return outbound.Job{}, false, nil
	}
	job := q.claimJobs[0]
	q.claimJobs = q.claimJobs[1:]
	return job, true, nil
}

func (q *fakeQueue) Complete(_ context.Context, jobID string) error {
	if q.completeErr != nil {
		return q.completeErr
	}
	q.completed = append(q.completed, jobID)
	return nil
}

func (q *fakeQueue) Fail(_ context.Context, jobID string, reason string) error {
	if q.failErr != nil {
		return q.failErr
	}
	q.failed[jobID] = reason
	return nil
}

type fakeFileStorage struct {
	files map[string][]byte
	opens int
	puts  int
}

func newFakeFileStorage() *fakeFileStorage {
	return &fakeFileStorage{files: make(map[string][]byte)}
}

func (f *fakeFileStorage) Put(_ context.Context, key string, content io.Reader, _ string) (outbound.StoredFile, error) {
	data, err := io.ReadAll(content)
	if err != nil {
		return outbound.StoredFile{}, err
	}
	f.files[key] = data
	f.puts++
	return outbound.StoredFile{Key: key, SizeBytes: int64(len(data)), Checksum: "stored"}, nil
}

func (f *fakeFileStorage) Open(_ context.Context, key string) (io.ReadCloser, error) {
	data, ok := f.files[key]
	if !ok {
		return nil, fmt.Errorf("file %q is missing", key)
	}
	f.opens++
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (f *fakeFileStorage) Delete(_ context.Context, key string) error {
	delete(f.files, key)
	return nil
}

type fakeExtractor struct {
	result outbound.ExtractResult
	err    error
	inputs []outbound.ExtractInput
}

func (e *fakeExtractor) Extract(_ context.Context, in outbound.ExtractInput) (outbound.ExtractResult, error) {
	e.inputs = append(e.inputs, in)
	if e.err != nil {
		return outbound.ExtractResult{}, e.err
	}
	return e.result, nil
}

type fakeIDs struct {
	next string
	err  error
}

func (g *fakeIDs) NewID(context.Context) (string, error) {
	if g.err != nil {
		return "", g.err
	}
	return g.next, nil
}

func newTestSource(t *testing.T, allowProcessing bool) *domainreferencesource.ReferenceSource {
	t.Helper()
	id, err := domainreferencesource.NewID("src-1")
	if err != nil {
		t.Fatalf("source id: %v", err)
	}
	title, err := domainreferencesource.NewTitle("A Reference")
	if err != nil {
		t.Fatalf("title: %v", err)
	}
	bibliographic, err := domainreferencesource.NewBibliographic("Jane Doe", "", 2022, "Example Press", "", "", "", "en")
	if err != nil {
		t.Fatalf("bibliographic: %v", err)
	}
	policies, err := domainreferencesource.NewPolicies(allowProcessing, false, false, 0)
	if err != nil {
		t.Fatalf("policies: %v", err)
	}
	source, err := domainreferencesource.NewReferenceSource(
		id, title, domainreferencesource.SourceTypeTextbook, bibliographic,
		domainreferencesource.AccessLicensed, policies, "", "", "owner-1", testBase,
	)
	if err != nil {
		t.Fatalf("source: %v", err)
	}
	assetID, err := domainreferencesource.NewAssetID("asset-1")
	if err != nil {
		t.Fatalf("asset id: %v", err)
	}
	asset, err := domainreferencesource.NewSourceAsset(assetID, "sources/asset-1.txt", "asset-1.txt", "text/plain", 128, "checksum-1", testBase.Add(time.Minute))
	if err != nil {
		t.Fatalf("asset: %v", err)
	}
	if err := source.AddAsset(asset, testBase.Add(time.Minute)); err != nil {
		t.Fatalf("add asset: %v", err)
	}
	return source
}

func newPendingExtraction(t *testing.T) *domainsourceextraction.Extraction {
	t.Helper()
	id, err := domainsourceextraction.NewID("ext-1")
	if err != nil {
		t.Fatalf("extraction id: %v", err)
	}
	sourceID, err := domainsourceextraction.NewSourceID("src-1")
	if err != nil {
		t.Fatalf("source id: %v", err)
	}
	assetID, err := domainsourceextraction.NewAssetID("asset-1")
	if err != nil {
		t.Fatalf("asset id: %v", err)
	}
	extraction, err := domainsourceextraction.NewExtraction(id, sourceID, assetID, "checksum-1", 1, testBase)
	if err != nil {
		t.Fatalf("new extraction: %v", err)
	}
	return extraction
}

func TestStartCreatesPendingExtractionAndEnqueues(t *testing.T) {
	ctx := context.Background()
	sources := newFakeSourceRepo()
	sources.put(newTestSource(t, true))
	extractions := newFakeExtractionRepo()
	queue := newFakeQueue()

	start := sourceextractionuc.NewStart(sources, extractions, &fakeIDs{next: "ext-1"}, queue, func() time.Time { return testBase })
	view, err := start.Start(ctx, inbound.StartSourceExtractionInput{Actor: testActor, SourceID: "src-1", AssetID: "asset-1"})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if view.ID != "ext-1" || view.Status != "pending" || view.Number != 1 {
		t.Fatalf("view = %+v", view)
	}
	if view.AssetChecksum != "checksum-1" || view.SourceID != "src-1" || view.AssetID != "asset-1" {
		t.Fatalf("identity mismatch: %+v", view)
	}
	if len(queue.enqueued) != 1 {
		t.Fatalf("enqueued = %d", len(queue.enqueued))
	}
	job := queue.enqueued[0]
	if job.jobType != sourceextractionuc.ExtractionJobType {
		t.Fatalf("job type = %q", job.jobType)
	}
	if job.key != "source_extraction:ext-1" {
		t.Fatalf("idempotency key = %q", job.key)
	}
	var payload map[string]string
	if err := json.Unmarshal(job.payload, &payload); err != nil {
		t.Fatalf("payload: %v", err)
	}
	if payload["extraction_id"] != "ext-1" {
		t.Fatalf("payload = %v", payload)
	}
	if _, err := extractions.FindByID(ctx, mustExtractionID(t, "ext-1")); err != nil {
		t.Fatalf("find created extraction: %v", err)
	}
}

func TestStartRejectsProcessingDisabled(t *testing.T) {
	sources := newFakeSourceRepo()
	sources.put(newTestSource(t, false))
	start := sourceextractionuc.NewStart(sources, newFakeExtractionRepo(), &fakeIDs{next: "ext-1"}, newFakeQueue(), func() time.Time { return testBase })

	_, err := start.Start(context.Background(), inbound.StartSourceExtractionInput{Actor: testActor, SourceID: "src-1", AssetID: "asset-1"})
	if customerrors.CodeOf(err) != "reference_source_processing_not_allowed" {
		t.Fatalf("error = %v", err)
	}
}

func TestProcessSucceedsAndStoresArtifact(t *testing.T) {
	ctx := context.Background()
	sources := newFakeSourceRepo()
	sources.put(newTestSource(t, true))
	extractions := newFakeExtractionRepo()
	extractions.put(newPendingExtraction(t))
	files := newFakeFileStorage()
	files.files["sources/asset-1.txt"] = []byte("first paragraph\n\nsecond paragraph")
	extractor := &fakeExtractor{result: outbound.ExtractResult{
		ParserName:    "text",
		ParserVersion: "1",
		Segments: []outbound.ExtractedSegment{
			{Kind: "paragraph", Order: 1, ParagraphStart: 1, ParagraphEnd: 1, CharStart: 0, CharEnd: 15, Text: "first paragraph"},
			{Kind: "paragraph", Order: 2, ParagraphStart: 2, ParagraphEnd: 2, CharStart: 17, CharEnd: 33, Text: "second paragraph"},
		},
	}}
	process := sourceextractionuc.NewProcess(sources, extractions, files, extractor, func() time.Time { return testBase.Add(time.Minute) })

	view, err := process.Process(ctx, inbound.ProcessSourceExtractionInput{Actor: testActor, ExtractionID: "ext-1"})
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if view.Status != "succeeded" || view.ParserName != "text" || view.ParserVersion != "1" {
		t.Fatalf("view = %+v", view)
	}
	if view.SegmentCount != 2 || len(view.Segments) != 2 {
		t.Fatalf("segments = %d/%d", view.SegmentCount, len(view.Segments))
	}
	if view.ArtifactRef != "extractions/ext-1.json" {
		t.Fatalf("artifact = %q", view.ArtifactRef)
	}
	if view.Segments[0].Order != 1 || view.Segments[1].Order != 2 {
		t.Fatalf("segment order mismatch")
	}
	if view.Segments[0].Preview != "first paragraph" {
		t.Fatalf("preview = %q", view.Segments[0].Preview)
	}
	wantHash := sha256.Sum256([]byte("first paragraph"))
	if view.Segments[0].TextHash != hex.EncodeToString(wantHash[:]) {
		t.Fatalf("hash = %q", view.Segments[0].TextHash)
	}
	if extractor.inputs[0].ContentType != "text/plain" || extractor.inputs[0].Checksum != "checksum-1" {
		t.Fatalf("extract input mismatch: %+v", extractor.inputs[0])
	}
	if files.puts != 1 || files.opens != 1 {
		t.Fatalf("storage puts=%d opens=%d", files.puts, files.opens)
	}
	var artifact map[string]any
	if err := json.Unmarshal(files.files["extractions/ext-1.json"], &artifact); err != nil {
		t.Fatalf("artifact json: %v", err)
	}
	if artifact["extraction_id"] != "ext-1" {
		t.Fatalf("artifact = %v", artifact)
	}

	// A second call must not open the source again or change a terminal state.
	again, err := process.Process(ctx, inbound.ProcessSourceExtractionInput{Actor: testActor, ExtractionID: "ext-1"})
	if err != nil {
		t.Fatalf("process again: %v", err)
	}
	if again.Status != "succeeded" || files.opens != 1 {
		t.Fatalf("idempotency failed: status=%s opens=%d", again.Status, files.opens)
	}
}

func TestProcessRecordsExtractorFailure(t *testing.T) {
	ctx := context.Background()
	sources := newFakeSourceRepo()
	sources.put(newTestSource(t, true))
	extractions := newFakeExtractionRepo()
	extractions.put(newPendingExtraction(t))
	files := newFakeFileStorage()
	files.files["sources/asset-1.txt"] = []byte("content")
	extractor := &fakeExtractor{err: errors.New("parser exploded")}
	process := sourceextractionuc.NewProcess(sources, extractions, files, extractor, func() time.Time { return testBase.Add(time.Minute) })

	view, err := process.Process(ctx, inbound.ProcessSourceExtractionInput{Actor: testActor, ExtractionID: "ext-1"})
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if view.Status != "failed" || !strings.Contains(view.FailureReason, "parser exploded") {
		t.Fatalf("view = %+v", view)
	}
	stored, err := extractions.FindByID(ctx, mustExtractionID(t, "ext-1"))
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if !stored.Extraction.IsFailed() {
		t.Fatalf("stored status = %s", stored.Extraction.Status())
	}
}

func TestProcessRejectsChangedChecksum(t *testing.T) {
	ctx := context.Background()
	sources := newFakeSourceRepo()
	sources.put(newTestSource(t, true))

	id, _ := domainsourceextraction.NewID("ext-1")
	sourceID, _ := domainsourceextraction.NewSourceID("src-1")
	assetID, _ := domainsourceextraction.NewAssetID("asset-1")
	extraction, err := domainsourceextraction.NewExtraction(id, sourceID, assetID, "different-checksum", 1, testBase)
	if err != nil {
		t.Fatalf("new extraction: %v", err)
	}
	extractions := newFakeExtractionRepo()
	extractions.put(extraction)

	process := sourceextractionuc.NewProcess(sources, extractions, newFakeFileStorage(), &fakeExtractor{}, func() time.Time { return testBase.Add(time.Minute) })
	view, err := process.Process(ctx, inbound.ProcessSourceExtractionInput{Actor: testActor, ExtractionID: "ext-1"})
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if view.Status != "failed" || !strings.Contains(view.FailureReason, "checksum") {
		t.Fatalf("view = %+v", view)
	}
}

func TestGetAndList(t *testing.T) {
	ctx := context.Background()
	sources := newFakeSourceRepo()
	sources.put(newTestSource(t, true))
	extractions := newFakeExtractionRepo()
	extractions.put(newPendingExtraction(t))
	second := newPendingExtraction(t)
	// Give the second extraction a distinct identity and number.
	secondID, _ := domainsourceextraction.NewID("ext-2")
	sourceID, _ := domainsourceextraction.NewSourceID("src-1")
	assetID, _ := domainsourceextraction.NewAssetID("asset-1")
	second, err := domainsourceextraction.NewExtraction(secondID, sourceID, assetID, "checksum-1", 2, testBase)
	if err != nil {
		t.Fatalf("second extraction: %v", err)
	}
	extractions.put(second)

	get := sourceextractionuc.NewGet(extractions, sources)
	view, err := get.Get(ctx, inbound.GetSourceExtractionInput{Actor: testActor, ExtractionID: "ext-1"})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if view.ID != "ext-1" || view.Status != "pending" {
		t.Fatalf("view = %+v", view)
	}

	list := sourceextractionuc.NewList(extractions, sources)
	page, err := list.List(ctx, inbound.ListSourceExtractionsInput{Actor: testActor, SourceID: "src-1", Page: 2, PageSize: 500})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if page.Page != 2 || page.PageSize != 100 || page.Total != 2 {
		t.Fatalf("page = %+v", page)
	}
	if extractions.lastFilter.Limit != 100 || extractions.lastFilter.Offset != 100 {
		t.Fatalf("filter = %+v", extractions.lastFilter)
	}
}

type fakeProcessor struct {
	calls []string
	view  inbound.SourceExtractionView
	err   error
}

func (p *fakeProcessor) Process(_ context.Context, in inbound.ProcessSourceExtractionInput) (inbound.SourceExtractionView, error) {
	p.calls = append(p.calls, in.ExtractionID)
	return p.view, p.err
}

func TestWorkerClaimsCompletesAndFails(t *testing.T) {
	queue := newFakeQueue()
	queue.claimJobs = []outbound.Job{
		{ID: "job-1", Type: sourceextractionuc.ExtractionJobType, Payload: []byte(`{"extraction_id":"ext-1"}`)},
		{ID: "job-2", Type: sourceextractionuc.ExtractionJobType, Payload: []byte(`{"extraction_id":"ext-2"}`)},
	}
	processor := &fakeProcessor{}
	worker := sourceextractionuc.NewWorker(queue, processor, nil, "worker-1")

	processed, err := worker.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("run once: %v", err)
	}
	if !processed || len(processor.calls) != 1 || processor.calls[0] != "ext-1" {
		t.Fatalf("calls = %v processed=%v", processor.calls, processed)
	}
	if len(queue.completed) != 1 || queue.completed[0] != "job-1" {
		t.Fatalf("completed = %v", queue.completed)
	}

	processor.err = errors.New("boom")
	processed, err = worker.RunOnce(context.Background())
	if !processed || err == nil {
		t.Fatalf("expected failed job, processed=%v err=%v", processed, err)
	}
	if !strings.Contains(queue.failed["job-2"], "boom") {
		t.Fatalf("failed = %v", queue.failed)
	}
}

func mustExtractionID(t *testing.T, raw string) domainsourceextraction.ID {
	t.Helper()
	id, err := domainsourceextraction.NewID(raw)
	if err != nil {
		t.Fatalf("extraction id %q: %v", raw, err)
	}
	return id
}

func TestExtractionOperationsRejectOtherOwner(t *testing.T) {
	ctx := context.Background()

	t.Run("start", func(t *testing.T) {
		sources := newFakeSourceRepo()
		sources.put(newTestSource(t, true))
		queue := newFakeQueue()
		start := sourceextractionuc.NewStart(sources, newFakeExtractionRepo(), &fakeIDs{next: "ext-1"}, queue, func() time.Time { return testBase })

		_, err := start.Start(ctx, inbound.StartSourceExtractionInput{Actor: otherActor, SourceID: "src-1", AssetID: "asset-1"})
		if customerrors.CodeOf(err) != "reference_source_not_found" || customerrors.KindOf(err) != customerrors.KindNotFound {
			t.Fatalf("error = %v", err)
		}
		if len(queue.enqueued) != 0 {
			t.Fatalf("enqueued = %d, want 0", len(queue.enqueued))
		}
	})

	t.Run("get", func(t *testing.T) {
		sources := newFakeSourceRepo()
		sources.put(newTestSource(t, true))
		extractions := newFakeExtractionRepo()
		extractions.put(newPendingExtraction(t))

		_, err := sourceextractionuc.NewGet(extractions, sources).Get(ctx, inbound.GetSourceExtractionInput{Actor: otherActor, ExtractionID: "ext-1"})
		if customerrors.CodeOf(err) != "source_extraction_not_found" || customerrors.KindOf(err) != customerrors.KindNotFound {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("list", func(t *testing.T) {
		sources := newFakeSourceRepo()
		sources.put(newTestSource(t, true))
		extractions := newFakeExtractionRepo()
		extractions.put(newPendingExtraction(t))

		_, err := sourceextractionuc.NewList(extractions, sources).List(ctx, inbound.ListSourceExtractionsInput{Actor: otherActor, SourceID: "src-1"})
		if customerrors.CodeOf(err) != "reference_source_not_found" {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("process", func(t *testing.T) {
		sources := newFakeSourceRepo()
		sources.put(newTestSource(t, true))
		extractions := newFakeExtractionRepo()
		extractions.put(newPendingExtraction(t))
		files := newFakeFileStorage()
		files.files["sources/asset-1.txt"] = []byte("content")

		process := sourceextractionuc.NewProcess(sources, extractions, files, &fakeExtractor{}, func() time.Time { return testBase.Add(time.Minute) })
		_, err := process.Process(ctx, inbound.ProcessSourceExtractionInput{Actor: otherActor, ExtractionID: "ext-1"})
		if customerrors.CodeOf(err) != "source_extraction_not_found" {
			t.Fatalf("error = %v", err)
		}
		if files.opens != 0 {
			t.Fatalf("opens = %d, want 0", files.opens)
		}
	})
}
