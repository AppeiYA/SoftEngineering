package sourceanalysis_test

import (
	"testing"
	"time"

	"github.com/seplatform/backend/internal/domain/sourceanalysis"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

var testBase = time.Date(2026, time.December, 20, 9, 0, 0, 0, time.UTC)

func testID(t *testing.T) sourceanalysis.ID {
	t.Helper()
	id, err := sourceanalysis.NewID("analysis-1")
	if err != nil {
		t.Fatalf("analysis id: %v", err)
	}
	return id
}

func testRefs() []sourceanalysis.ExtractionRef {
	return []sourceanalysis.ExtractionRef{{
		ExtractionID:  "ext-1",
		SourceID:      "src-1",
		AssetChecksum: "checksum-1",
		ParserName:    "text",
		ParserVersion: "1",
	}}
}

func newAnalysis(t *testing.T) *sourceanalysis.Analysis {
	t.Helper()
	analysis, err := sourceanalysis.NewAnalysis(testID(t), "owner-1", "fingerprint-1", "source_analysis", 1, testRefs(), testBase)
	if err != nil {
		t.Fatalf("new analysis: %v", err)
	}
	return analysis
}

func TestNewAnalysisStartsPending(t *testing.T) {
	analysis := newAnalysis(t)
	if analysis.Status() != sourceanalysis.StatusPending {
		t.Fatalf("status = %s", analysis.Status())
	}
	if analysis.IsTerminal() {
		t.Fatal("pending analysis must not be terminal")
	}
	if len(analysis.Extractions()) != 1 || analysis.Extractions()[0].ExtractionID != "ext-1" {
		t.Fatalf("refs = %+v", analysis.Extractions())
	}
}

func TestNewAnalysisRejectsBadInput(t *testing.T) {
	if _, err := sourceanalysis.NewAnalysis(testID(t), "", "f", "p", 1, testRefs(), testBase); customerrors.CodeOf(err) != "source_analysis_owner_invalid" {
		t.Fatalf("owner error = %v", err)
	}
	if _, err := sourceanalysis.NewAnalysis(testID(t), "owner-1", "", "p", 1, testRefs(), testBase); customerrors.CodeOf(err) != "source_analysis_fingerprint_invalid" {
		t.Fatalf("fingerprint error = %v", err)
	}
	if _, err := sourceanalysis.NewAnalysis(testID(t), "owner-1", "f", "p", 0, testRefs(), testBase); customerrors.CodeOf(err) != "source_analysis_prompt_version_invalid" {
		t.Fatalf("version error = %v", err)
	}
	if _, err := sourceanalysis.NewAnalysis(testID(t), "owner-1", "f", "p", 1, nil, testBase); customerrors.CodeOf(err) != "source_analysis_extractions_required" {
		t.Fatalf("refs error = %v", err)
	}
	refs := append(testRefs(), testRefs()...)
	if _, err := sourceanalysis.NewAnalysis(testID(t), "owner-1", "f", "p", 1, refs, testBase); customerrors.CodeOf(err) != "source_analysis_extraction_duplicate" {
		t.Fatalf("duplicate error = %v", err)
	}
}

func newEvidence(t *testing.T, extractionID string) sourceanalysis.Evidence {
	t.Helper()
	evidence, err := sourceanalysis.NewEvidence(sourceanalysis.EvidenceInput{
		ID:           "ev-1",
		ExtractionID: extractionID,
		SegmentID:    "seg-1",
		Claim:        "A claim",
		TextHash:     "hash-1",
		Preview:      "preview",
		PageStart:    1,
		PageEnd:      1,
	})
	if err != nil {
		t.Fatalf("new evidence: %v", err)
	}
	return evidence
}

func newFinding(t *testing.T) sourceanalysis.Finding {
	t.Helper()
	finding, err := sourceanalysis.NewFinding(sourceanalysis.FindingInput{
		ID: "finding-1", Kind: sourceanalysis.FindingConcept, Title: "A concept", Detail: "A detail",
	})
	if err != nil {
		t.Fatalf("new finding: %v", err)
	}
	return finding
}

func TestLifecycle(t *testing.T) {
	analysis := newAnalysis(t)
	if err := analysis.MarkRunning(testBase.Add(time.Second)); err != nil {
		t.Fatalf("mark running: %v", err)
	}
	if analysis.Status() != sourceanalysis.StatusRunning {
		t.Fatalf("status = %s", analysis.Status())
	}
	if err := analysis.MarkRunning(testBase.Add(2 * time.Second)); customerrors.KindOf(err) != customerrors.KindConflict {
		t.Fatalf("second mark running = %v", err)
	}
	if err := analysis.Succeed(
		[]sourceanalysis.Finding{newFinding(t)},
		[]sourceanalysis.Evidence{newEvidence(t, "ext-1")},
		"openai-compatible", "model-1", testBase.Add(3*time.Second),
	); err != nil {
		t.Fatalf("succeed: %v", err)
	}
	if analysis.Status() != sourceanalysis.StatusSucceeded || !analysis.IsTerminal() {
		t.Fatalf("status = %s", analysis.Status())
	}
	if analysis.Provider() != "openai-compatible" || analysis.Model() != "model-1" {
		t.Fatalf("provider/model = %q/%q", analysis.Provider(), analysis.Model())
	}
	if err := analysis.Fail("late failure", testBase.Add(4*time.Second)); customerrors.KindOf(err) != customerrors.KindConflict {
		t.Fatalf("fail after success = %v", err)
	}
	if err := analysis.SetSuperseded(testBase.Add(5 * time.Second)); err != nil {
		t.Fatalf("supersede: %v", err)
	}
	if analysis.Status() != sourceanalysis.StatusSuperseded {
		t.Fatalf("status = %s", analysis.Status())
	}
}

func TestSucceedRejectsUndeclaredExtractionEvidence(t *testing.T) {
	analysis := newAnalysis(t)
	if err := analysis.MarkRunning(testBase.Add(time.Second)); err != nil {
		t.Fatalf("mark running: %v", err)
	}
	err := analysis.Succeed(nil, []sourceanalysis.Evidence{newEvidence(t, "ext-other")}, "provider", "model", testBase.Add(2*time.Second))
	if customerrors.CodeOf(err) != "source_evidence_extraction_undeclared" {
		t.Fatalf("error = %v", err)
	}
	if analysis.Status() != sourceanalysis.StatusRunning {
		t.Fatalf("status = %s", analysis.Status())
	}
}

func TestFailRecordsReason(t *testing.T) {
	analysis := newAnalysis(t)
	if err := analysis.Fail("provider timed out", testBase.Add(time.Second)); err != nil {
		t.Fatalf("fail: %v", err)
	}
	if analysis.Status() != sourceanalysis.StatusFailed || analysis.FailureReason() != "provider timed out" {
		t.Fatalf("analysis = %s %q", analysis.Status(), analysis.FailureReason())
	}
}
