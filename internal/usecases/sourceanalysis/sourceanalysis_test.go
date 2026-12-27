package sourceanalysis_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	domainreferencesource "github.com/seplatform/backend/internal/domain/referencesource"
	domainsourceanalysis "github.com/seplatform/backend/internal/domain/sourceanalysis"
	domainsourceextraction "github.com/seplatform/backend/internal/domain/sourceextraction"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
	sourceanalysisuc "github.com/seplatform/backend/internal/usecases/sourceanalysis"
)

var testBase = time.Date(2026, time.December, 20, 10, 0, 0, 0, time.UTC)

var testActor = inbound.Identity{UserID: "owner-1"}
var otherActor = inbound.Identity{UserID: "owner-2"}

type fakeSourceRepo struct {
	sources map[string]outbound.StoredReferenceSource
}

func newFakeSourceRepo(t *testing.T) *fakeSourceRepo {
	t.Helper()
	repo := &fakeSourceRepo{sources: make(map[string]outbound.StoredReferenceSource)}
	id, _ := domainreferencesource.NewID("src-1")
	title, _ := domainreferencesource.NewTitle("A Reference")
	bibliographic, _ := domainreferencesource.NewBibliographic("Jane Doe", "", 2022, "Example Press", "", "", "", "en")
	policies, _ := domainreferencesource.NewPolicies(true, false, false, 0)
	source, err := domainreferencesource.NewReferenceSource(
		id, title, domainreferencesource.SourceTypeTextbook, bibliographic,
		domainreferencesource.AccessLicensed, policies, "", "", "owner-1", testBase,
	)
	if err != nil {
		t.Fatalf("source: %v", err)
	}
	assetID, _ := domainreferencesource.NewAssetID("asset-1")
	asset, err := domainreferencesource.NewSourceAsset(assetID, "sources/asset-1.txt", "asset-1.txt", "text/plain", 128, "checksum-1", testBase)
	if err != nil {
		t.Fatalf("asset: %v", err)
	}
	if err := source.AddAsset(asset, testBase); err != nil {
		t.Fatalf("add asset: %v", err)
	}
	repo.sources["src-1"] = outbound.StoredReferenceSource{Source: source, Version: 1}
	return repo
}

func (r *fakeSourceRepo) Create(context.Context, *domainreferencesource.ReferenceSource) error {
	return nil
}

func (r *fakeSourceRepo) Update(context.Context, outbound.StoredReferenceSource) error { return nil }

func (r *fakeSourceRepo) FindByID(_ context.Context, id domainreferencesource.ID) (outbound.StoredReferenceSource, error) {
	stored, ok := r.sources[id.String()]
	if !ok {
		return outbound.StoredReferenceSource{}, outbound.ErrReferenceSourceNotFound
	}
	return stored, nil
}

func (r *fakeSourceRepo) List(context.Context, outbound.ReferenceSourceFilter) ([]*domainreferencesource.ReferenceSource, int, error) {
	return nil, 0, nil
}

type fakeExtractionRepo struct {
	items map[string]outbound.StoredSourceExtraction
}

func newFakeExtractionRepo(t *testing.T) *fakeExtractionRepo {
	t.Helper()
	repo := &fakeExtractionRepo{items: make(map[string]outbound.StoredSourceExtraction)}
	extraction := succeededExtraction(t)
	repo.items[extraction.ID().String()] = outbound.StoredSourceExtraction{Extraction: extraction, Version: 2}
	return repo
}

func (r *fakeExtractionRepo) Create(context.Context, *domainsourceextraction.Extraction) error {
	return nil
}

func (r *fakeExtractionRepo) Update(context.Context, outbound.StoredSourceExtraction) error {
	return errors.New("not used")
}

func (r *fakeExtractionRepo) FindByID(_ context.Context, id domainsourceextraction.ID) (outbound.StoredSourceExtraction, error) {
	stored, ok := r.items[id.String()]
	if !ok {
		return outbound.StoredSourceExtraction{}, outbound.ErrSourceExtractionNotFound
	}
	return stored, nil
}

func (r *fakeExtractionRepo) ListBySource(context.Context, domainsourceextraction.SourceID, outbound.SourceExtractionFilter) ([]*domainsourceextraction.Extraction, int, error) {
	return nil, 0, nil
}

func (r *fakeExtractionRepo) NextNumber(context.Context, domainsourceextraction.SourceID) (int, error) {
	return 1, nil
}

func succeededExtraction(t *testing.T) *domainsourceextraction.Extraction {
	t.Helper()
	id, _ := domainsourceextraction.NewID("ext-1")
	sourceID, _ := domainsourceextraction.NewSourceID("src-1")
	assetID, _ := domainsourceextraction.NewAssetID("asset-1")
	extraction, err := domainsourceextraction.NewExtraction(id, sourceID, assetID, "checksum-1", 1, testBase)
	if err != nil {
		t.Fatalf("extraction: %v", err)
	}
	segment, err := domainsourceextraction.NewSegment(domainsourceextraction.SegmentInput{
		ID: "seg-1", Kind: domainsourceextraction.SegmentParagraph, ParagraphStart: 1, ParagraphEnd: 1,
		Order: 1, TextHash: "hash-1", Preview: "A first paragraph",
	})
	if err != nil {
		t.Fatalf("segment: %v", err)
	}
	if err := extraction.MarkRunning(testBase.Add(30 * time.Second)); err != nil {
		t.Fatalf("mark running: %v", err)
	}
	if err := extraction.Succeed([]domainsourceextraction.Segment{segment}, "extractions/ext-1.json", "text", "1", testBase.Add(time.Minute)); err != nil {
		t.Fatalf("succeed extraction: %v", err)
	}
	return extraction
}

type fakeAnalysisRepo struct {
	items     map[string]outbound.StoredSourceAnalysis
	createErr error
	updateErr error
}

func newFakeAnalysisRepo() *fakeAnalysisRepo {
	return &fakeAnalysisRepo{items: make(map[string]outbound.StoredSourceAnalysis)}
}

func (r *fakeAnalysisRepo) Create(_ context.Context, analysis *domainsourceanalysis.Analysis) error {
	if r.createErr != nil {
		return r.createErr
	}
	r.items[analysis.ID().String()] = outbound.StoredSourceAnalysis{Analysis: analysis, Version: 1}
	return nil
}

func (r *fakeAnalysisRepo) Update(_ context.Context, stored outbound.StoredSourceAnalysis) error {
	if r.updateErr != nil {
		return r.updateErr
	}
	key := stored.Analysis.ID().String()
	current, ok := r.items[key]
	if !ok {
		return outbound.ErrSourceAnalysisNotFound
	}
	if current.Version != stored.Version {
		return outbound.ErrSourceAnalysisConflict
	}
	r.items[key] = outbound.StoredSourceAnalysis{Analysis: stored.Analysis, Version: current.Version + 1}
	return nil
}

func (r *fakeAnalysisRepo) FindByID(_ context.Context, id domainsourceanalysis.ID) (outbound.StoredSourceAnalysis, error) {
	stored, ok := r.items[id.String()]
	if !ok {
		return outbound.StoredSourceAnalysis{}, outbound.ErrSourceAnalysisNotFound
	}
	return stored, nil
}

func (r *fakeAnalysisRepo) ListByExtraction(_ context.Context, extractionID domainsourceextraction.ID, filter outbound.SourceAnalysisFilter) ([]*domainsourceanalysis.Analysis, int, error) {
	items := make([]*domainsourceanalysis.Analysis, 0, len(r.items))
	for _, stored := range r.items {
		for _, ref := range stored.Analysis.Extractions() {
			if ref.ExtractionID == extractionID.String() {
				items = append(items, stored.Analysis)
				break
			}
		}
	}
	return items, len(items), nil
}

type enqueuedJob struct {
	jobType string
	payload []byte
	key     string
}

type fakeQueue struct {
	enqueued   []enqueuedJob
	enqueueErr error
}

func (q *fakeQueue) Enqueue(_ context.Context, jobType string, payload []byte, idempotencyKey string) (string, error) {
	if q.enqueueErr != nil {
		return "", q.enqueueErr
	}
	q.enqueued = append(q.enqueued, enqueuedJob{jobType: jobType, payload: payload, key: idempotencyKey})
	return fmt.Sprintf("job-%d", len(q.enqueued)), nil
}

func (q *fakeQueue) Claim(context.Context, string, time.Duration) (outbound.Job, bool, error) {
	return outbound.Job{}, false, nil
}

func (q *fakeQueue) Complete(context.Context, string) error { return nil }

func (q *fakeQueue) Fail(context.Context, string, string) error { return nil }

type fakeFiles struct {
	files map[string][]byte
	opens int
}

func newFakeFiles() *fakeFiles {
	return &fakeFiles{files: map[string][]byte{}}
}

func (f *fakeFiles) Put(_ context.Context, key string, content io.Reader, _ string) (outbound.StoredFile, error) {
	data, err := io.ReadAll(content)
	if err != nil {
		return outbound.StoredFile{}, err
	}
	f.files[key] = data
	return outbound.StoredFile{Key: key, SizeBytes: int64(len(data))}, nil
}

func (f *fakeFiles) Open(_ context.Context, key string) (io.ReadCloser, error) {
	data, ok := f.files[key]
	if !ok {
		return nil, fmt.Errorf("file %q is missing", key)
	}
	f.opens++
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (f *fakeFiles) Delete(context.Context, string) error { return nil }

type fakeAI struct {
	inputs []inbound.AICompletionInput
	result inbound.AICompletionResult
	err    error
}

func (f *fakeAI) Complete(_ context.Context, in inbound.AICompletionInput) (inbound.AICompletionResult, error) {
	f.inputs = append(f.inputs, in)
	if f.err != nil {
		return inbound.AICompletionResult{}, f.err
	}
	return f.result, nil
}

type fakeIDs struct {
	prefix string
	next   int
}

func (g *fakeIDs) NewID(context.Context) (string, error) {
	g.next++
	return fmt.Sprintf("%s-%d", g.prefix, g.next), nil
}

func goodAIResult() inbound.AICompletionResult {
	return inbound.AICompletionResult{
		StructuredOutput: []byte(`{
			"findings": [
				{"kind": "concept", "title": "Functions", "detail": "Functions group statements under a name."}
			],
			"evidence": [
				{"claim": "The source introduces functions.", "extraction_id": "ext-1", "segment_id": "seg-1"}
			]
		}`),
		Provider: "openai-compatible",
		Model:    "test-model",
	}
}

func newFixture(t *testing.T) (*fakeSourceRepo, *fakeExtractionRepo, *fakeAnalysisRepo, *fakeQueue, *fakeFiles, *fakeAI) {
	t.Helper()
	sources := newFakeSourceRepo(t)
	extractions := newFakeExtractionRepo(t)
	analyses := newFakeAnalysisRepo()
	queue := &fakeQueue{}
	files := newFakeFiles()
	artifact, err := json.Marshal(map[string]any{
		"segments": []map[string]string{{"id": "seg-1", "text": "A first paragraph about functions."}},
	})
	if err != nil {
		t.Fatalf("artifact json: %v", err)
	}
	files.files["extractions/ext-1.json"] = artifact
	return sources, extractions, analyses, queue, files, &fakeAI{result: goodAIResult()}
}

func TestStartCreatesPendingAnalysisAndEnqueues(t *testing.T) {
	sources, extractions, analyses, queue, _, _ := newFixture(t)
	start := sourceanalysisuc.NewStart(analyses, extractions, sources, &fakeIDs{prefix: "analysis"}, queue, func() time.Time { return testBase.Add(2 * time.Minute) })

	view, err := start.Start(context.Background(), inbound.StartSourceAnalysisInput{Actor: testActor, ExtractionIDs: []string{"ext-1", "ext-1"}})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if view.Status != "pending" || view.ID == "" || view.OwnerID != "owner-1" {
		t.Fatalf("view = %+v", view)
	}
	if len(view.Extractions) != 1 || view.Extractions[0].AssetChecksum != "checksum-1" {
		t.Fatalf("refs = %+v", view.Extractions)
	}
	if view.InputFingerprint == "" || view.PromptID != sourceanalysisuc.PromptID || view.PromptVersion != 1 {
		t.Fatalf("input = %+v", view)
	}
	if len(queue.enqueued) != 1 || queue.enqueued[0].jobType != sourceanalysisuc.AnalysisJobType {
		t.Fatalf("queue = %+v", queue.enqueued)
	}
	if queue.enqueued[0].key != "source_analysis:"+view.ID {
		t.Fatalf("key = %q", queue.enqueued[0].key)
	}
	id, _ := domainsourceanalysis.NewID(view.ID)
	if _, err := analyses.FindByID(context.Background(), id); err != nil {
		t.Fatalf("stored analysis: %v", err)
	}
}

func TestStartRejectsBadInputs(t *testing.T) {
	sources, extractions, analyses, queue, _, _ := newFixture(t)
	start := sourceanalysisuc.NewStart(analyses, extractions, sources, &fakeIDs{prefix: "analysis"}, queue, func() time.Time { return testBase.Add(2 * time.Minute) })

	if _, err := start.Start(context.Background(), inbound.StartSourceAnalysisInput{ExtractionIDs: []string{"ext-1"}}); customerrors.KindOf(err) != customerrors.KindUnauthorized {
		t.Fatalf("unauthenticated error = %v", err)
	}
	if _, err := start.Start(context.Background(), inbound.StartSourceAnalysisInput{Actor: testActor}); customerrors.CodeOf(err) != "source_analysis_extractions_required" {
		t.Fatalf("empty input error = %v", err)
	}
	if _, err := start.Start(context.Background(), inbound.StartSourceAnalysisInput{Actor: otherActor, ExtractionIDs: []string{"ext-1"}}); customerrors.CodeOf(err) != "reference_source_not_found" {
		t.Fatalf("other owner error = %v", err)
	}
	if len(queue.enqueued) != 0 {
		t.Fatalf("enqueued = %d", len(queue.enqueued))
	}

	pending := newFakeExtractionRepo(t)
	pendingExtraction := pending.items["ext-1"].Extraction
	_ = pendingExtraction
	unfinished := newFakeExtractionRepo(t)
	id, _ := domainsourceextraction.NewID("ext-1")
	sourceID, _ := domainsourceextraction.NewSourceID("src-1")
	assetID, _ := domainsourceextraction.NewAssetID("asset-1")
	pendingExtraction, err := domainsourceextraction.NewExtraction(id, sourceID, assetID, "checksum-1", 1, testBase)
	if err != nil {
		t.Fatalf("pending extraction: %v", err)
	}
	unfinished.items["ext-1"] = outbound.StoredSourceExtraction{Extraction: pendingExtraction, Version: 1}
	startUnfinished := sourceanalysisuc.NewStart(analyses, unfinished, sources, &fakeIDs{prefix: "analysis"}, queue, func() time.Time { return testBase.Add(2 * time.Minute) })
	if _, err := startUnfinished.Start(context.Background(), inbound.StartSourceAnalysisInput{Actor: testActor, ExtractionIDs: []string{"ext-1"}}); customerrors.CodeOf(err) != "source_extraction_not_ready" {
		t.Fatalf("unfinished error = %v", err)
	}
}

func TestProcessStoresFindingsAndEvidence(t *testing.T) {
	sources, extractions, analyses, queue, files, ai := newFixture(t)
	start := sourceanalysisuc.NewStart(analyses, extractions, sources, &fakeIDs{prefix: "analysis"}, queue, func() time.Time { return testBase.Add(2 * time.Minute) })
	created, err := start.Start(context.Background(), inbound.StartSourceAnalysisInput{Actor: testActor, ExtractionIDs: []string{"ext-1"}})
	if err != nil {
		t.Fatalf("start: %v", err)
	}

	process := sourceanalysisuc.NewProcess(analyses, extractions, sources, files, ai, &fakeIDs{prefix: "result"}, func() time.Time { return testBase.Add(3 * time.Minute) })
	view, err := process.Process(context.Background(), inbound.ProcessSourceAnalysisInput{Actor: testActor, AnalysisID: created.ID})
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if view.Status != "succeeded" || len(view.Findings) != 1 || len(view.Evidence) != 1 {
		t.Fatalf("view = %+v", view)
	}
	if view.Provider != "openai-compatible" || view.Model != "test-model" {
		t.Fatalf("provider = %q model = %q", view.Provider, view.Model)
	}
	evidence := view.Evidence[0]
	if evidence.ExtractionID != "ext-1" || evidence.SegmentID != "seg-1" || evidence.TextHash != "hash-1" {
		t.Fatalf("evidence snapshot = %+v", evidence)
	}
	if evidence.Preview != "A first paragraph" || evidence.ParagraphStart != 1 {
		t.Fatalf("evidence locator = %+v", evidence)
	}
	if len(ai.inputs) != 1 {
		t.Fatalf("ai calls = %d", len(ai.inputs))
	}
	call := ai.inputs[0]
	if call.PromptID != sourceanalysisuc.PromptID || call.PromptVersion != 1 || call.UserID != "owner-1" {
		t.Fatalf("ai input = %+v", call)
	}
	if call.JSONSchema == nil || !strings.Contains(call.PromptVariables["segments"], "segment=seg-1") {
		t.Fatalf("prompt content = %q", call.PromptVariables["segments"])
	}

	// A finished analysis is immutable: a second process call must not call
	// the model again.
	again, err := process.Process(context.Background(), inbound.ProcessSourceAnalysisInput{Actor: testActor, AnalysisID: created.ID})
	if err != nil {
		t.Fatalf("process again: %v", err)
	}
	if again.Status != "succeeded" || len(ai.inputs) != 1 {
		t.Fatalf("idempotency failed: status=%s calls=%d", again.Status, len(ai.inputs))
	}
}

func TestProcessFailsOnUnknownEvidenceSegment(t *testing.T) {
	sources, extractions, analyses, queue, files, ai := newFixture(t)
	ai.result.StructuredOutput = []byte(`{
		"findings": [{"kind": "concept", "title": "A", "detail": "B"}],
		"evidence": [{"claim": "C", "extraction_id": "ext-1", "segment_id": "seg-999"}]
	}`)
	start := sourceanalysisuc.NewStart(analyses, extractions, sources, &fakeIDs{prefix: "analysis"}, queue, func() time.Time { return testBase.Add(2 * time.Minute) })
	created, err := start.Start(context.Background(), inbound.StartSourceAnalysisInput{Actor: testActor, ExtractionIDs: []string{"ext-1"}})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	process := sourceanalysisuc.NewProcess(analyses, extractions, sources, files, ai, &fakeIDs{prefix: "result"}, func() time.Time { return testBase.Add(3 * time.Minute) })

	view, err := process.Process(context.Background(), inbound.ProcessSourceAnalysisInput{Actor: testActor, AnalysisID: created.ID})
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if view.Status != "failed" || !strings.Contains(view.FailureReason, "not analysed") {
		t.Fatalf("view = %+v", view)
	}
	if len(view.Evidence) != 0 {
		t.Fatalf("evidence = %+v", view.Evidence)
	}
}

func TestProcessRecordsModelFailure(t *testing.T) {
	sources, extractions, analyses, queue, files, ai := newFixture(t)
	ai.err = customerrors.Unavailable("ai_unavailable", "the AI provider is not available")
	start := sourceanalysisuc.NewStart(analyses, extractions, sources, &fakeIDs{prefix: "analysis"}, queue, func() time.Time { return testBase.Add(2 * time.Minute) })
	created, err := start.Start(context.Background(), inbound.StartSourceAnalysisInput{Actor: testActor, ExtractionIDs: []string{"ext-1"}})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	process := sourceanalysisuc.NewProcess(analyses, extractions, sources, files, ai, &fakeIDs{prefix: "result"}, func() time.Time { return testBase.Add(3 * time.Minute) })

	view, err := process.Process(context.Background(), inbound.ProcessSourceAnalysisInput{Actor: testActor, AnalysisID: created.ID})
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if view.Status != "failed" || !strings.Contains(view.FailureReason, "not available") {
		t.Fatalf("view = %+v", view)
	}
}

func TestGetAndListScopeToOwner(t *testing.T) {
	sources, extractions, analyses, queue, _, _ := newFixture(t)
	start := sourceanalysisuc.NewStart(analyses, extractions, sources, &fakeIDs{prefix: "analysis"}, queue, func() time.Time { return testBase.Add(2 * time.Minute) })
	created, err := start.Start(context.Background(), inbound.StartSourceAnalysisInput{Actor: testActor, ExtractionIDs: []string{"ext-1"}})
	if err != nil {
		t.Fatalf("start: %v", err)
	}

	get := sourceanalysisuc.NewGet(analyses)
	view, err := get.Get(context.Background(), inbound.GetSourceAnalysisInput{Actor: testActor, AnalysisID: created.ID})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if view.ID != created.ID {
		t.Fatalf("view = %+v", view)
	}
	if _, err := get.Get(context.Background(), inbound.GetSourceAnalysisInput{Actor: otherActor, AnalysisID: created.ID}); customerrors.CodeOf(err) != "source_analysis_not_found" || customerrors.KindOf(err) != customerrors.KindNotFound {
		t.Fatalf("other owner get error = %v", err)
	}

	list := sourceanalysisuc.NewList(analyses, extractions, sources)
	page, err := list.List(context.Background(), inbound.ListSourceAnalysesInput{Actor: testActor, ExtractionID: "ext-1", Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != created.ID {
		t.Fatalf("page = %+v", page)
	}
	if _, err := list.List(context.Background(), inbound.ListSourceAnalysesInput{Actor: otherActor, ExtractionID: "ext-1"}); customerrors.CodeOf(err) != "reference_source_not_found" {
		t.Fatalf("other owner list error = %v", err)
	}
}

func TestProcessRejectsOtherOwner(t *testing.T) {
	sources, extractions, analyses, queue, files, ai := newFixture(t)
	start := sourceanalysisuc.NewStart(analyses, extractions, sources, &fakeIDs{prefix: "analysis"}, queue, func() time.Time { return testBase.Add(2 * time.Minute) })
	created, err := start.Start(context.Background(), inbound.StartSourceAnalysisInput{Actor: testActor, ExtractionIDs: []string{"ext-1"}})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	process := sourceanalysisuc.NewProcess(analyses, extractions, sources, files, ai, &fakeIDs{prefix: "result"}, func() time.Time { return testBase.Add(3 * time.Minute) })

	_, err = process.Process(context.Background(), inbound.ProcessSourceAnalysisInput{Actor: otherActor, AnalysisID: created.ID})
	if customerrors.CodeOf(err) != "source_analysis_not_found" {
		t.Fatalf("error = %v", err)
	}
	if len(ai.inputs) != 0 {
		t.Fatalf("ai calls = %d", len(ai.inputs))
	}
}
