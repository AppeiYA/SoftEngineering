package http_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/seplatform/backend/internal/adapters/inbound/http"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// fakeSourcePorts implements every reference source inbound port. Each method
// returns an empty view unless the test sets a hook.
type fakeSourcePorts struct{}

func (f *fakeSourcePorts) Register(ctx context.Context, in inbound.RegisterReferenceSourceInput) (inbound.ReferenceSourceView, error) {
	return inbound.ReferenceSourceView{}, nil
}

func (f *fakeSourcePorts) Update(ctx context.Context, in inbound.UpdateReferenceSourceInput) (inbound.ReferenceSourceView, error) {
	return inbound.ReferenceSourceView{}, nil
}

func (f *fakeSourcePorts) Archive(ctx context.Context, in inbound.ArchiveReferenceSourceInput) (inbound.ReferenceSourceView, error) {
	return inbound.ReferenceSourceView{}, nil
}

func (f *fakeSourcePorts) Get(ctx context.Context, in inbound.GetReferenceSourceInput) (inbound.ReferenceSourceView, error) {
	return inbound.ReferenceSourceView{}, nil
}

func (f *fakeSourcePorts) List(ctx context.Context, in inbound.ListReferenceSourcesInput) (inbound.ReferenceSourceList, error) {
	return inbound.ReferenceSourceList{}, nil
}

func (f *fakeSourcePorts) AddAsset(ctx context.Context, in inbound.AddSourceAssetInput) (inbound.ReferenceSourceView, error) {
	return inbound.ReferenceSourceView{}, nil
}

func (f *fakeSourcePorts) SupersedeAsset(ctx context.Context, in inbound.SupersedeSourceAssetInput) (inbound.ReferenceSourceView, error) {
	return inbound.ReferenceSourceView{}, nil
}

// fakeExtractionPorts implements every source extraction inbound port.
type fakeExtractionPorts struct{}

func (f *fakeExtractionPorts) Start(ctx context.Context, in inbound.StartSourceExtractionInput) (inbound.SourceExtractionView, error) {
	return inbound.SourceExtractionView{}, nil
}

func (f *fakeExtractionPorts) Get(ctx context.Context, in inbound.GetSourceExtractionInput) (inbound.SourceExtractionView, error) {
	return inbound.SourceExtractionView{}, nil
}

func (f *fakeExtractionPorts) List(ctx context.Context, in inbound.ListSourceExtractionsInput) (inbound.SourceExtractionList, error) {
	return inbound.SourceExtractionList{}, nil
}

func (f *fakeExtractionPorts) Process(ctx context.Context, in inbound.ProcessSourceExtractionInput) (inbound.SourceExtractionView, error) {
	return inbound.SourceExtractionView{}, nil
}

// fakeAnalysisPorts implements every source analysis inbound port.
type fakeAnalysisPorts struct{}

func (f *fakeAnalysisPorts) Start(ctx context.Context, in inbound.StartSourceAnalysisInput) (inbound.SourceAnalysisView, error) {
	return inbound.SourceAnalysisView{}, nil
}

func (f *fakeAnalysisPorts) Get(ctx context.Context, in inbound.GetSourceAnalysisInput) (inbound.SourceAnalysisView, error) {
	return inbound.SourceAnalysisView{}, nil
}

func (f *fakeAnalysisPorts) List(ctx context.Context, in inbound.ListSourceAnalysesInput) (inbound.SourceAnalysisList, error) {
	return inbound.SourceAnalysisList{}, nil
}

func (f *fakeAnalysisPorts) Process(ctx context.Context, in inbound.ProcessSourceAnalysisInput) (inbound.SourceAnalysisView, error) {
	return inbound.SourceAnalysisView{}, nil
}

// fakeFileStorage accepts any write and reads back an empty stream.
type fakeFileStorage struct{}

func (fakeFileStorage) Put(ctx context.Context, key string, content io.Reader, contentType string) (outbound.StoredFile, error) {
	return outbound.StoredFile{Key: key, SizeBytes: 1, Checksum: "checksum"}, nil
}

func (fakeFileStorage) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("")), nil
}

func (fakeFileStorage) Delete(ctx context.Context, key string) error { return nil }

// fakeUploadIDs returns one stable id per call.
type fakeUploadIDs struct{ next int }

func (f *fakeUploadIDs) NewID(ctx context.Context) (string, error) {
	f.next++
	return "generated-id", nil
}

// newTestSourceHandler builds the source handler with fake ports.
func newTestSourceHandler(t *testing.T) *http.SourceHandler {
	t.Helper()
	ports := &fakeSourcePorts{}
	handler, err := http.NewSourceHandler(http.SourceDependencies{
		Register:       ports,
		Update:         ports,
		Archive:        ports,
		Get:            ports,
		List:           ports,
		AddAsset:       ports,
		SupersedeAsset: ports,
		Files:          fakeFileStorage{},
		IDs:            &fakeUploadIDs{},
	})
	if err != nil {
		t.Fatalf("build source handler: %v", err)
	}
	return handler
}

// newTestExtractionHandler builds the extraction handler with fake ports.
func newTestExtractionHandler(t *testing.T) *http.ExtractionHandler {
	t.Helper()
	ports := &fakeExtractionPorts{}
	handler, err := http.NewExtractionHandler(http.ExtractionDependencies{
		Start:   ports,
		Get:     ports,
		List:    ports,
		Process: ports,
	})
	if err != nil {
		t.Fatalf("build extraction handler: %v", err)
	}
	return handler
}

// newTestAnalysisHandler builds the analysis handler with fake ports.
func newTestAnalysisHandler(t *testing.T) *http.AnalysisHandler {
	t.Helper()
	ports := &fakeAnalysisPorts{}
	handler, err := http.NewAnalysisHandler(http.AnalysisDependencies{
		Start:   ports,
		Get:     ports,
		List:    ports,
		Process: ports,
	})
	if err != nil {
		t.Fatalf("build analysis handler: %v", err)
	}
	return handler
}
