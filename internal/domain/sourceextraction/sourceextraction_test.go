package sourceextraction

import (
	"testing"
	"time"
)

var testNow = time.Date(2026, time.December, 12, 10, 0, 0, 0, time.UTC)

func mustExtraction(t *testing.T) *Extraction {
	t.Helper()
	id, _ := NewID("ext-1")
	sourceID, _ := NewSourceID("src-1")
	assetID, _ := NewAssetID("asset-1")
	e, err := NewExtraction(id, sourceID, assetID, "checksum-1", 1, testNow)
	if err != nil {
		t.Fatalf("new extraction: %v", err)
	}
	return e
}

func mustSegment(t *testing.T, order int, id string) Segment {
	t.Helper()
	s, err := NewSegment(SegmentInput{
		ID:             id,
		Kind:           SegmentParagraph,
		Order:          order,
		ParagraphStart: order,
		ParagraphEnd:   order,
		TextHash:       "hash-" + id,
		Preview:        "preview " + id,
	})
	if err != nil {
		t.Fatalf("segment %q: %v", id, err)
	}
	return s
}

func TestExtractionLifecycle(t *testing.T) {
	e := mustExtraction(t)
	if !e.IsPending() {
		t.Fatalf("expected pending")
	}
	if err := e.MarkRunning(testNow.Add(time.Minute)); err != nil {
		t.Fatalf("mark running: %v", err)
	}
	if !e.IsRunning() || e.StartedAt().IsZero() {
		t.Fatalf("expected running")
	}
	segments := []Segment{mustSegment(t, 1, "seg-1"), mustSegment(t, 2, "seg-2")}
	if err := e.Succeed(segments, "extractions/ext-1.json", "text", "1", testNow.Add(2*time.Minute)); err != nil {
		t.Fatalf("succeed: %v", err)
	}
	if !e.IsSucceeded() || e.ArtifactRef() != "extractions/ext-1.json" || e.ParserName() != "text" {
		t.Fatalf("unexpected succeeded state")
	}
	if e.SegmentCount() != 2 || e.FinishedAt().IsZero() {
		t.Fatalf("segments/finish missing")
	}
	if err := e.MarkRunning(testNow.Add(3 * time.Minute)); err == nil {
		t.Fatalf("expected terminal extraction to reject start")
	}
}

func TestExtractionFail(t *testing.T) {
	e := mustExtraction(t)
	if err := e.Fail("parser failed", testNow.Add(time.Minute)); err != nil {
		t.Fatalf("fail: %v", err)
	}
	if !e.IsFailed() || e.FailureReason() != "parser failed" {
		t.Fatalf("unexpected failed state")
	}
	if err := e.Succeed(nil, "ref", "text", "1", testNow.Add(2*time.Minute)); err == nil {
		t.Fatalf("expected failed extraction to reject success")
	}
}

func TestExtractionRejectsInvalidSegmentOrder(t *testing.T) {
	e := mustExtraction(t)
	if err := e.MarkRunning(testNow.Add(time.Minute)); err != nil {
		t.Fatalf("mark running: %v", err)
	}
	segments := []Segment{mustSegment(t, 2, "seg-2")}
	if err := e.Succeed(segments, "ref", "text", "1", testNow.Add(2*time.Minute)); err == nil {
		t.Fatalf("expected invalid order to fail")
	}
}

func TestExtractionRestoreValidates(t *testing.T) {
	id, _ := NewID("ext-1")
	sourceID, _ := NewSourceID("src-1")
	assetID, _ := NewAssetID("asset-1")
	segments := []Segment{mustSegment(t, 2, "seg-1")}
	_, err := RestoreExtraction(
		id, sourceID, assetID, "checksum-1", 1, StatusSucceeded,
		"text", "1", "ref", "",
		segments, testNow, testNow.Add(time.Minute), testNow, testNow.Add(time.Minute),
	)
	if err == nil {
		t.Fatalf("expected restore to reject non-contiguous segments")
	}
}

func TestSegmentRejectsInvalidLocators(t *testing.T) {
	_, err := NewSegment(SegmentInput{
		ID:        "seg-1",
		Kind:      SegmentPage,
		Order:     1,
		PageStart: 5,
		PageEnd:   3,
		TextHash:  "hash",
	})
	if err == nil {
		t.Fatalf("expected backwards page range to fail")
	}
}
