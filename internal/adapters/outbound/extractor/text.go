// Package extractor holds document extraction adapters. The text adapter is
// intentionally small: it proves the port and the locator model without
// pretending that every source is a PDF or that one parser handles every
// format.
package extractor

import (
	"context"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/seplatform/backend/internal/ports/outbound"
)

// Text extracts plain text and Markdown paragraphs.
type Text struct{}

var _ outbound.DocumentExtractor = Text{}

// NewText builds the text extractor.
func NewText() Text { return Text{} }

// Extract splits the input into non-empty paragraphs and keeps byte offsets.
func (Text) Extract(ctx context.Context, in outbound.ExtractInput) (outbound.ExtractResult, error) {
	if err := ctx.Err(); err != nil {
		return outbound.ExtractResult{}, err
	}
	contentType := strings.ToLower(strings.TrimSpace(in.ContentType))
	if !strings.HasPrefix(contentType, "text/plain") &&
		!strings.HasPrefix(contentType, "text/markdown") &&
		!strings.HasPrefix(contentType, "text/x-markdown") {
		return outbound.ExtractResult{}, fmt.Errorf("extractor: content type %q is not supported by the text adapter", in.ContentType)
	}
	if in.Content == nil {
		return outbound.ExtractResult{}, fmt.Errorf("extractor: content stream is missing")
	}
	raw, err := io.ReadAll(in.Content)
	if err != nil {
		return outbound.ExtractResult{}, fmt.Errorf("extractor: read content: %w", err)
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if strings.TrimSpace(text) == "" {
		return outbound.ExtractResult{}, fmt.Errorf("extractor: document has no text")
	}

	segments := make([]outbound.ExtractedSegment, 0)
	order := 0
	pos := 0
	for pos < len(text) {
		for pos < len(text) && isSpaceByte(text[pos]) {
			pos++
		}
		if pos >= len(text) {
			break
		}
		start := pos
		end := len(text)
		if rel := strings.Index(text[pos:], "\n\n"); rel >= 0 {
			end = pos + rel
		}
		for end > start && isSpaceByte(text[end-1]) {
			end--
		}
		paragraph := text[start:end]
		if paragraph != "" {
			order++
			segments = append(segments, outbound.ExtractedSegment{
				Kind:           "paragraph",
				Order:          order,
				ParagraphStart: order,
				ParagraphEnd:   order,
				CharStart:      start,
				CharEnd:        end,
				Text:           paragraph,
			})
		}
		pos = end
	}
	if len(segments) == 0 {
		return outbound.ExtractResult{}, fmt.Errorf("extractor: document has no text")
	}
	return outbound.ExtractResult{
		Segments:      segments,
		ParserName:    "text",
		ParserVersion: "1",
	}, nil
}

func isSpaceByte(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

// Preview returns at most max runes from the start of text.
func Preview(text string, max int) string {
	text = strings.TrimSpace(text)
	if max < 1 || utf8.RuneCountInString(text) <= max {
		return text
	}
	runes := []rune(text)
	return string(runes[:max])
}
