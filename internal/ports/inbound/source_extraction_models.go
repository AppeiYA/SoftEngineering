package inbound

import "time"

// StartSourceExtractionInput starts one extraction for one exact asset. Only
// the owner of the source may start one.
type StartSourceExtractionInput struct {
	Actor    Identity
	SourceID string
	AssetID  string
}

// GetSourceExtractionInput asks for one extraction. Only the owner of its
// source may read it.
type GetSourceExtractionInput struct {
	Actor        Identity
	ExtractionID string
}

// ListSourceExtractionsInput asks for one page of extractions of a source.
type ListSourceExtractionsInput struct {
	Actor    Identity
	SourceID string
	Page     int
	PageSize int
}

// ProcessSourceExtractionInput is the command for one extraction attempt. The
// worker passes the owner of the source; an empty Actor skips the owner check
// only for a trusted background job.
type ProcessSourceExtractionInput struct {
	Actor        Identity
	ExtractionID string
}

// SourceSegmentView is one located segment as the client sees it.
type SourceSegmentView struct {
	ID             string
	ParentID       string
	Kind           string
	Label          string
	PageStart      int
	PageEnd        int
	SlideStart     int
	SlideEnd       int
	ChapterLabel   string
	SectionLabel   string
	ParagraphStart int
	ParagraphEnd   int
	CharStart      int
	CharEnd        int
	Order          int
	TextHash       string
	Preview        string
}

// SourceExtractionView is one extraction with its ordered segments.
type SourceExtractionView struct {
	ID            string
	SourceID      string
	AssetID       string
	AssetChecksum string
	Number        int
	Status        string
	ParserName    string
	ParserVersion string
	ArtifactRef   string
	FailureReason string
	SegmentCount  int
	Segments      []SourceSegmentView
	StartedAt     time.Time
	FinishedAt    time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// SourceExtractionListItem is one row of an extraction list.
type SourceExtractionListItem struct {
	ID            string
	SourceID      string
	AssetID       string
	AssetChecksum string
	Number        int
	Status        string
	ParserName    string
	ParserVersion string
	SegmentCount  int
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// SourceExtractionList is one page of extractions.
type SourceExtractionList struct {
	Items    []SourceExtractionListItem
	Total    int
	Page     int
	PageSize int
}
