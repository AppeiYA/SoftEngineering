package inbound

import "context"

// ReferenceSourceRegister creates a catalog entry.
type ReferenceSourceRegister interface {
	Register(ctx context.Context, in RegisterReferenceSourceInput) (ReferenceSourceView, error)
}

// ReferenceSourceUpdater replaces the descriptive fields of a source.
type ReferenceSourceUpdater interface {
	Update(ctx context.Context, in UpdateReferenceSourceInput) (ReferenceSourceView, error)
}

// ReferenceSourceArchiver archives a source.
type ReferenceSourceArchiver interface {
	Archive(ctx context.Context, in ArchiveReferenceSourceInput) (ReferenceSourceView, error)
}

// ReferenceSourceGetter returns one source.
type ReferenceSourceGetter interface {
	Get(ctx context.Context, in GetReferenceSourceInput) (ReferenceSourceView, error)
}

// ReferenceSourceLister returns one page of sources.
type ReferenceSourceLister interface {
	List(ctx context.Context, in ListReferenceSourcesInput) (ReferenceSourceList, error)
}

// SourceAssetAdder registers an uploaded file for a source.
type SourceAssetAdder interface {
	AddAsset(ctx context.Context, in AddSourceAssetInput) (ReferenceSourceView, error)
}

// SourceAssetSuperseder retires an active asset.
type SourceAssetSuperseder interface {
	SupersedeAsset(ctx context.Context, in SupersedeSourceAssetInput) (ReferenceSourceView, error)
}
