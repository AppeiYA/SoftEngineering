package inbound

import "time"

// The models in this file are the input and output of the reference source
// use cases. They are plain data and carry no domain type or transport tag.

// RegisterReferenceSourceInput creates a new source catalog entry.
type RegisterReferenceSourceInput struct {
	Title string

	SourceType string

	Authors         string
	Edition         string
	PublicationYear int
	Publisher       string
	URL             string
	VersionLabel    string
	ISBN            string
	Language        string

	AccessPolicy string

	AllowProcessing     bool
	AllowQuotation      bool
	AllowRedistribution bool
	MaxExcerptChars     int

	RightsHolder string
	LicenseNote  string
	OwnerID      string
}

// UpdateReferenceSourceInput replaces the descriptive fields of one source.
type UpdateReferenceSourceInput struct {
	SourceID string

	Title string

	SourceType string

	Authors         string
	Edition         string
	PublicationYear int
	Publisher       string
	URL             string
	VersionLabel    string
	ISBN            string
	Language        string

	AccessPolicy string

	AllowProcessing     bool
	AllowQuotation      bool
	AllowRedistribution bool
	MaxExcerptChars     int

	RightsHolder string
	LicenseNote  string
	OwnerID      string
}

// ArchiveReferenceSourceInput archives one source.
type ArchiveReferenceSourceInput struct {
	SourceID string
}

// GetReferenceSourceInput asks for one source.
type GetReferenceSourceInput struct {
	SourceID string
}

// ListReferenceSourcesInput asks for one page of sources.
type ListReferenceSourcesInput struct {
	Page     int
	PageSize int
}

// AddSourceAssetInput registers an uploaded file for a source. The bytes are
// stored by the file storage adapter before this call.
type AddSourceAssetInput struct {
	SourceID         string
	StorageKey       string
	OriginalFilename string
	ContentType      string
	SizeBytes        int64
	Checksum         string
}

// SupersedeSourceAssetInput retires one active asset.
type SupersedeSourceAssetInput struct {
	SourceID string
	AssetID  string
}

// SourceAssetView is one asset as the client sees it.
type SourceAssetView struct {
	ID               string
	StorageKey       string
	OriginalFilename string
	ContentType      string
	SizeBytes        int64
	Checksum         string
	Status           string
	UploadedAt       time.Time
}

// ReferenceSourceView is one source with all of its assets.
type ReferenceSourceView struct {
	ID string

	Title      string
	SourceType string

	Authors         string
	Edition         string
	PublicationYear int
	Publisher       string
	URL             string
	VersionLabel    string
	ISBN            string
	Language        string

	AccessPolicy string

	AllowProcessing     bool
	AllowQuotation      bool
	AllowRedistribution bool
	MaxExcerptChars     int

	RightsHolder string
	LicenseNote  string
	OwnerID      string
	Status       string

	Assets []SourceAssetView

	CreatedAt time.Time
	UpdatedAt time.Time
}

// ReferenceSourceListItem is one row of a source list.
type ReferenceSourceListItem struct {
	ID           string
	Title        string
	SourceType   string
	AccessPolicy string
	Status       string
	AssetCount   int
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// ReferenceSourceList is one page of sources.
type ReferenceSourceList struct {
	Items    []ReferenceSourceListItem
	Total    int
	Page     int
	PageSize int
}
