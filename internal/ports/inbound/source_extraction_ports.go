package inbound

import "context"

// SourceExtractionStarter creates a pending extraction and enqueues it.
type SourceExtractionStarter interface {
	Start(ctx context.Context, in StartSourceExtractionInput) (SourceExtractionView, error)
}

// SourceExtractionGetter returns one extraction.
type SourceExtractionGetter interface {
	Get(ctx context.Context, in GetSourceExtractionInput) (SourceExtractionView, error)
}

// SourceExtractionLister returns one page of a source's extractions.
type SourceExtractionLister interface {
	List(ctx context.Context, in ListSourceExtractionsInput) (SourceExtractionList, error)
}

// SourceExtractionProcessor runs one extraction job.
type SourceExtractionProcessor interface {
	Process(ctx context.Context, in ProcessSourceExtractionInput) (SourceExtractionView, error)
}
