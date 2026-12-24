package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/seplatform/backend/internal/adapters/outbound/postgres"
	domainsourceanalysis "github.com/seplatform/backend/internal/domain/sourceanalysis"
	"github.com/seplatform/backend/internal/ports/outbound"
)

func mustAnalysisID(t *testing.T, raw string) domainsourceanalysis.ID {
	t.Helper()
	id, err := domainsourceanalysis.NewID(raw)
	if err != nil {
		t.Fatalf("analysis id %q: %v", raw, err)
	}
	return id
}

func analysisRefs() []domainsourceanalysis.ExtractionRef {
	return []domainsourceanalysis.ExtractionRef{{
		ExtractionID:  "ext-1",
		SourceID:      "src-1",
		AssetChecksum: "checksum-1",
		ParserName:    "text",
		ParserVersion: "1",
	}}
}

func createAnalysis(t *testing.T) *domainsourceanalysis.Analysis {
	t.Helper()
	analysis, err := domainsourceanalysis.NewAnalysis(
		mustAnalysisID(t, "analysis-1"),
		"user-1",
		"fingerprint-1",
		"source_analysis",
		1,
		analysisRefs(),
		testBase.Add(time.Hour),
	)
	if err != nil {
		t.Fatalf("new analysis: %v", err)
	}
	return analysis
}

func TestSourceAnalysisRepositoryCreateFindAndUpdate(t *testing.T) {
	pool := newTestPool(t)
	createExtractionSource(t)
	extractionRepo := postgres.NewSourceExtractionRepository(pool)
	ctx := context.Background()
	if err := extractionRepo.Create(ctx, newSucceededExtraction(t, "ext-1", 1)); err != nil {
		t.Fatalf("create extraction: %v", err)
	}

	repo := postgres.NewSourceAnalysisRepository(pool)
	analysis := createAnalysis(t)
	if err := repo.Create(ctx, analysis); err != nil {
		t.Fatalf("create analysis: %v", err)
	}

	stored, err := repo.FindByID(ctx, mustAnalysisID(t, "analysis-1"))
	if err != nil {
		t.Fatalf("find analysis: %v", err)
	}
	if stored.Version != 1 {
		t.Fatalf("version = %d, want 1", stored.Version)
	}
	if stored.Analysis.Status() != domainsourceanalysis.StatusPending {
		t.Fatalf("status = %s", stored.Analysis.Status())
	}
	if len(stored.Analysis.Extractions()) != 1 || stored.Analysis.Extractions()[0].AssetChecksum != "checksum-1" {
		t.Fatalf("refs = %+v", stored.Analysis.Extractions())
	}

	if err := stored.Analysis.MarkRunning(testBase.Add(2 * time.Hour)); err != nil {
		t.Fatalf("mark running: %v", err)
	}
	if err := repo.Update(ctx, stored); err != nil {
		t.Fatalf("update running: %v", err)
	}

	stored, err = repo.FindByID(ctx, mustAnalysisID(t, "analysis-1"))
	if err != nil {
		t.Fatalf("find running: %v", err)
	}
	if stored.Version != 2 || stored.Analysis.Status() != domainsourceanalysis.StatusRunning {
		t.Fatalf("stored = %s version %d", stored.Analysis.Status(), stored.Version)
	}

	finding, err := domainsourceanalysis.NewFinding(domainsourceanalysis.FindingInput{
		ID: "finding-1", Kind: domainsourceanalysis.FindingConcept, Title: "Functions", Detail: "Functions group statements.",
	})
	if err != nil {
		t.Fatalf("finding: %v", err)
	}
	evidence, err := domainsourceanalysis.NewEvidence(domainsourceanalysis.EvidenceInput{
		ID: "ev-1", ExtractionID: "ext-1", SegmentID: "seg-1", Claim: "The source introduces functions.",
		TextHash: "hash-seg-1", Preview: "first", ParagraphStart: 1, ParagraphEnd: 1,
	})
	if err != nil {
		t.Fatalf("evidence: %v", err)
	}
	if err := stored.Analysis.Succeed(
		[]domainsourceanalysis.Finding{finding},
		[]domainsourceanalysis.Evidence{evidence},
		"openai-compatible", "test-model", testBase.Add(3*time.Hour),
	); err != nil {
		t.Fatalf("succeed: %v", err)
	}
	if err := repo.Update(ctx, stored); err != nil {
		t.Fatalf("update succeeded: %v", err)
	}

	stored, err = repo.FindByID(ctx, mustAnalysisID(t, "analysis-1"))
	if err != nil {
		t.Fatalf("find succeeded: %v", err)
	}
	if stored.Version != 3 || stored.Analysis.Status() != domainsourceanalysis.StatusSucceeded {
		t.Fatalf("stored = %s version %d", stored.Analysis.Status(), stored.Version)
	}
	if stored.Analysis.Provider() != "openai-compatible" || stored.Analysis.Model() != "test-model" {
		t.Fatalf("provider/model = %q/%q", stored.Analysis.Provider(), stored.Analysis.Model())
	}
	findings := stored.Analysis.Findings()
	if len(findings) != 1 || findings[0].Title() != "Functions" || findings[0].Kind() != domainsourceanalysis.FindingConcept {
		t.Fatalf("findings = %+v", findings)
	}
	evidenceItems := stored.Analysis.Evidence()
	if len(evidenceItems) != 1 || evidenceItems[0].TextHash() != "hash-seg-1" || evidenceItems[0].SegmentID() != "seg-1" {
		t.Fatalf("evidence = %+v", evidenceItems)
	}

	// A write with the old version must be refused.
	if err := repo.Update(ctx, outbound.StoredSourceAnalysis{Analysis: stored.Analysis, Version: 1}); !errors.Is(err, outbound.ErrSourceAnalysisConflict) {
		t.Fatalf("stale update error = %v", err)
	}
}

func TestSourceAnalysisRepositoryListByExtraction(t *testing.T) {
	pool := newTestPool(t)
	createExtractionSource(t)
	extractionRepo := postgres.NewSourceExtractionRepository(pool)
	ctx := context.Background()
	if err := extractionRepo.Create(ctx, newSucceededExtraction(t, "ext-1", 1)); err != nil {
		t.Fatalf("create extraction: %v", err)
	}

	repo := postgres.NewSourceAnalysisRepository(pool)
	if err := repo.Create(ctx, createAnalysis(t)); err != nil {
		t.Fatalf("create first analysis: %v", err)
	}
	second, err := domainsourceanalysis.NewAnalysis(
		mustAnalysisID(t, "analysis-2"),
		"user-1",
		"fingerprint-2",
		"source_analysis",
		1,
		analysisRefs(),
		testBase.Add(time.Hour+time.Minute),
	)
	if err != nil {
		t.Fatalf("new second analysis: %v", err)
	}
	if err := repo.Create(ctx, second); err != nil {
		t.Fatalf("create second analysis: %v", err)
	}

	items, total, err := repo.ListByExtraction(ctx, mustExtractionID(t, "ext-1"), outbound.SourceAnalysisFilter{Limit: 10})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if total != 2 || len(items) != 2 {
		t.Fatalf("total = %d, items = %d", total, len(items))
	}
	if items[0].ID().String() != "analysis-2" {
		t.Fatalf("first item = %s", items[0].ID().String())
	}

	missing := mustExtractionID(t, "ext-404")
	pending, err := domainsourceanalysis.NewAnalysis(
		mustAnalysisID(t, "analysis-3"),
		"user-1",
		"fingerprint-3",
		"source_analysis",
		1,
		[]domainsourceanalysis.ExtractionRef{{
			ExtractionID: "ext-404", SourceID: "src-1", AssetChecksum: "checksum-1",
			ParserName: "text", ParserVersion: "1",
		}},
		testBase.Add(2*time.Hour),
	)
	if err != nil {
		t.Fatalf("new analysis for missing extraction: %v", err)
	}
	if err := repo.Create(ctx, pending); err == nil {
		t.Fatal("expected the foreign key to refuse an extraction that does not exist")
	}
	if _, _, err := repo.ListByExtraction(ctx, missing, outbound.SourceAnalysisFilter{Limit: 10}); err != nil {
		t.Fatalf("list missing extraction: %v", err)
	}
}
