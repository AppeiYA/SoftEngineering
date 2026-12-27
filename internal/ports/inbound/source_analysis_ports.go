package inbound

import "context"

// SourceAnalysisStarter creates a pending source analysis and enqueues it.
type SourceAnalysisStarter interface {
	Start(ctx context.Context, in StartSourceAnalysisInput) (SourceAnalysisView, error)
}

// SourceAnalysisGetter returns one source analysis.
type SourceAnalysisGetter interface {
	Get(ctx context.Context, in GetSourceAnalysisInput) (SourceAnalysisView, error)
}

// SourceAnalysisLister returns one page of a source's analyses.
type SourceAnalysisLister interface {
	List(ctx context.Context, in ListSourceAnalysesInput) (SourceAnalysisList, error)
}

// SourceAnalysisProcessor runs one source analysis job.
type SourceAnalysisProcessor interface {
	Process(ctx context.Context, in ProcessSourceAnalysisInput) (SourceAnalysisView, error)
}
