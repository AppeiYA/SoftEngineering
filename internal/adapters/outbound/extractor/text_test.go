package extractor_test

import (
	"context"
	"strings"
	"testing"

	"github.com/seplatform/backend/internal/adapters/outbound/extractor"
	"github.com/seplatform/backend/internal/ports/outbound"
)

func TestTextExtractParagraphsAndOffsets(t *testing.T) {
	in := outbound.ExtractInput{
		ContentType: "text/plain; charset=utf-8",
		Content:     strings.NewReader("first paragraph\r\n\r\n  second paragraph  \r\n\r\nthird\nline"),
	}
	result, err := extractor.NewText().Extract(context.Background(), in)
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	if result.ParserName != "text" || result.ParserVersion != "1" {
		t.Fatalf("parser = %s/%s", result.ParserName, result.ParserVersion)
	}
	if len(result.Segments) != 3 {
		t.Fatalf("segments = %d", len(result.Segments))
	}
	first := result.Segments[0]
	if first.Text != "first paragraph" || first.CharStart != 0 || first.CharEnd != 15 {
		t.Fatalf("first = %+v", first)
	}
	second := result.Segments[1]
	if second.Text != "second paragraph" || second.Order != 2 {
		t.Fatalf("second = %+v", second)
	}
	third := result.Segments[2]
	if third.Text != "third\nline" || third.Order != 3 {
		t.Fatalf("third = %+v", third)
	}
}

func TestTextExtractRejectsUnsupportedContentType(t *testing.T) {
	_, err := extractor.NewText().Extract(context.Background(), outbound.ExtractInput{
		ContentType: "application/pdf",
		Content:     strings.NewReader("content"),
	})
	if err == nil {
		t.Fatal("expected unsupported content type error")
	}
}

func TestTextExtractRejectsEmptyInput(t *testing.T) {
	for name, in := range map[string]outbound.ExtractInput{
		"missing content": {ContentType: "text/plain"},
		"blank content":   {ContentType: "text/plain", Content: strings.NewReader("  \n\n\t")},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := extractor.NewText().Extract(context.Background(), in); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestPreviewTruncatesRunes(t *testing.T) {
	if got := extractor.Preview("  hello  ", 10); got != "hello" {
		t.Fatalf("preview = %q", got)
	}
	if got := extractor.Preview("héllo", 2); got != "hé" {
		t.Fatalf("preview = %q", got)
	}
}
