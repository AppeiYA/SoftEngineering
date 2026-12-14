package outbound

import (
	"context"
	"io"
)

// ExtractInput is one asset handed to a document extractor. Content is an open
// stream; the caller owns it and closes it.
type ExtractInput struct {
	SourceID         string
	AssetID          string
	OriginalFilename string
	ContentType      string
	Checksum         string
	Content          io.Reader
}

// ExtractedSegment is one located piece of text produced by an extractor.
type ExtractedSegment struct {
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
	Text           string
}

// ExtractResult is the complete output of one extraction attempt.
type ExtractResult struct {
	Segments      []ExtractedSegment
	ParserName    string
	ParserVersion string
}

// DocumentExtractor turns source bytes into ordered segments with locators.
// Implementations are format-specific and live in adapters.
type DocumentExtractor interface {
	Extract(ctx context.Context, in ExtractInput) (ExtractResult, error)
}
