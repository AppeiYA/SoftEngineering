package sourceanalysis

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	domainreferencesource "github.com/seplatform/backend/internal/domain/referencesource"
	domainsourceanalysis "github.com/seplatform/backend/internal/domain/sourceanalysis"
	domainsourceextraction "github.com/seplatform/backend/internal/domain/sourceextraction"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

const (
	// AnalysisPurpose is the AI usage purpose of an analysis call.
	AnalysisPurpose = "source_analysis"

	maxSegmentsPerCall = 200
	maxSegmentRunes    = 1500
	maxPromptChars     = 60000
	maxFailureRunes    = 2000
)

// analysisSchema is the strict JSON schema of the model answer. Findings are
// in the model's own words; evidence points at exact given segments.
const analysisSchema = `{
  "type": "object",
  "properties": {
    "findings": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "kind": {"type": "string", "enum": ["concept", "terminology", "difficulty", "prerequisite", "topic"]},
          "title": {"type": "string"},
          "detail": {"type": "string"}
        },
        "required": ["kind", "title", "detail"],
        "additionalProperties": false
      }
    },
    "evidence": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "claim": {"type": "string"},
          "extraction_id": {"type": "string"},
          "segment_id": {"type": "string"}
        },
        "required": ["claim", "extraction_id", "segment_id"],
        "additionalProperties": false
      }
    }
  },
  "required": ["findings", "evidence"],
  "additionalProperties": false
}`

// Process runs one analysis attempt: it reads the exact extraction artifacts,
// calls the shared AI port with the versioned analysis prompt, validates the
// evidence references and stores the structured result.
type Process struct {
	analyses    outbound.SourceAnalysisRepository
	extractions outbound.SourceExtractionRepository
	sources     outbound.ReferenceSourceRepository
	files       outbound.FileStorage
	ai          inbound.AICompletion
	ids         outbound.IDGenerator
	clock       func() time.Time
}

var _ inbound.SourceAnalysisProcessor = (*Process)(nil)

// NewProcess builds the use case.
func NewProcess(
	analyses outbound.SourceAnalysisRepository,
	extractions outbound.SourceExtractionRepository,
	sources outbound.ReferenceSourceRepository,
	files outbound.FileStorage,
	ai inbound.AICompletion,
	ids outbound.IDGenerator,
	clock func() time.Time,
) *Process {
	return &Process{analyses: analyses, extractions: extractions, sources: sources, files: files, ai: ai, ids: ids, clock: clock}
}

// Process loads the analysis, moves a pending one to running, runs the model
// call and records the result or a failure. A terminal analysis is returned
// unchanged; the command is idempotent for finished analyses.
func (u *Process) Process(ctx context.Context, in inbound.ProcessSourceAnalysisInput) (inbound.SourceAnalysisView, error) {
	analysisID, err := domainsourceanalysis.NewID(in.AnalysisID)
	if err != nil {
		return inbound.SourceAnalysisView{}, customerrors.NotFound("source_analysis_not_found", "source analysis was not found")
	}
	stored, err := loadAnalysis(ctx, u.analyses, analysisID)
	if err != nil {
		return inbound.SourceAnalysisView{}, err
	}
	if err := requireOwner(stored.Analysis, in.Actor); err != nil {
		return inbound.SourceAnalysisView{}, err
	}
	if stored.Analysis.IsTerminal() {
		return analysisView(stored.Analysis), nil
	}
	if stored.Analysis.Status() == domainsourceanalysis.StatusPending {
		if err := stored.Analysis.MarkRunning(maxTime(u.clock().UTC(), stored.Analysis.CreatedAt())); err != nil {
			return inbound.SourceAnalysisView{}, err
		}
		if err := saveAnalysis(ctx, u.analyses, stored); err != nil {
			return inbound.SourceAnalysisView{}, err
		}
		stored, err = loadAnalysis(ctx, u.analyses, analysisID)
		if err != nil {
			return inbound.SourceAnalysisView{}, err
		}
	}

	view, runErr := u.run(ctx, stored)
	if runErr == nil {
		return view, nil
	}
	if stored.Analysis.IsTerminal() {
		return inbound.SourceAnalysisView{}, runErr
	}
	return u.recordFailure(ctx, stored, runErr)
}

type loadedSegment struct {
	extractionID   string
	segmentID      string
	kind           string
	label          string
	text           string
	textHash       string
	preview        string
	pageStart      int
	pageEnd        int
	slideStart     int
	slideEnd       int
	paragraphStart int
	paragraphEnd   int
	charStart      int
	charEnd        int
}

func (u *Process) run(ctx context.Context, stored outbound.StoredSourceAnalysis) (inbound.SourceAnalysisView, error) {
	analysis := stored.Analysis
	segments, err := u.loadSegments(ctx, analysis)
	if err != nil {
		return inbound.SourceAnalysisView{}, err
	}
	if len(segments) == 0 {
		return inbound.SourceAnalysisView{}, fmt.Errorf("analysed extractions have no segments")
	}

	content := buildPromptContent(segments)
	result, err := u.ai.Complete(ctx, inbound.AICompletionInput{
		UserID:         analysis.OwnerID(),
		Purpose:        AnalysisPurpose,
		AuthoringRunID: analysis.ID().String(),
		PromptID:       analysis.PromptID(),
		PromptVersion:  analysis.PromptVersion(),
		PromptVariables: map[string]string{
			"segments": content,
		},
		JSONSchema: &inbound.AIJSONSchema{Name: "source_analysis", Schema: []byte(analysisSchema), Strict: true},
	})
	if err != nil {
		return inbound.SourceAnalysisView{}, err
	}

	findings, evidence, err := u.buildResult(ctx, result.StructuredOutput, segments)
	if err != nil {
		return inbound.SourceAnalysisView{}, err
	}
	provider := result.Provider
	model := result.Model
	if provider == "" {
		provider = "unknown"
	}
	if model == "" {
		model = "unknown"
	}
	if err := analysis.Succeed(findings, evidence, provider, model, maxTime(u.clock().UTC(), analysis.CreatedAt())); err != nil {
		return inbound.SourceAnalysisView{}, err
	}
	if err := saveAnalysis(ctx, u.analyses, stored); err != nil {
		return inbound.SourceAnalysisView{}, err
	}
	return analysisView(analysis), nil
}

// loadSegments reads each declared extraction and its artifact text. The
// segment snapshot (hash, locators, preview) comes from the extraction rows,
// never from the model answer.
func (u *Process) loadSegments(ctx context.Context, analysis *domainsourceanalysis.Analysis) ([]loadedSegment, error) {
	out := make([]loadedSegment, 0)
	for _, ref := range analysis.Extractions() {
		extractionID, err := domainsourceextraction.NewID(ref.ExtractionID)
		if err != nil {
			return nil, fmt.Errorf("analysis extraction id: %w", err)
		}
		stored, err := u.extractions.FindByID(ctx, extractionID)
		if err != nil {
			return nil, fmt.Errorf("load analysed extraction %q: %w", ref.ExtractionID, err)
		}
		if stored.Extraction == nil {
			return nil, fmt.Errorf("analysed extraction %q was not found", ref.ExtractionID)
		}
		extraction := stored.Extraction
		if extraction.AssetChecksum() != ref.AssetChecksum {
			return nil, fmt.Errorf("extraction %q changed since the analysis started", ref.ExtractionID)
		}
		if err := u.requireProcessingAllowed(ctx, ref.SourceID); err != nil {
			return nil, err
		}
		texts, err := u.loadArtifactTexts(ctx, extraction)
		if err != nil {
			return nil, err
		}
		for _, segment := range extraction.Segments() {
			out = append(out, loadedSegment{
				extractionID:   extraction.ID().String(),
				segmentID:      segment.ID(),
				kind:           string(segment.Kind()),
				label:          segment.Label(),
				text:           texts[segment.ID()],
				textHash:       segment.TextHash(),
				preview:        segment.Preview(),
				pageStart:      segment.PageStart(),
				pageEnd:        segment.PageEnd(),
				slideStart:     segment.SlideStart(),
				slideEnd:       segment.SlideEnd(),
				paragraphStart: segment.ParagraphStart(),
				paragraphEnd:   segment.ParagraphEnd(),
				charStart:      segment.CharStart(),
				charEnd:        segment.CharEnd(),
			})
			if len(out) >= maxSegmentsPerCall {
				return out, nil
			}
		}
	}
	return out, nil
}

func (u *Process) requireProcessingAllowed(ctx context.Context, rawSourceID string) error {
	sourceID, err := domainreferencesource.NewID(rawSourceID)
	if err != nil {
		return fmt.Errorf("analysed source id: %w", err)
	}
	stored, err := u.sources.FindByID(ctx, sourceID)
	if err != nil {
		return fmt.Errorf("load analysed source %q: %w", rawSourceID, err)
	}
	if stored.Source == nil {
		return fmt.Errorf("analysed source %q was not found", rawSourceID)
	}
	if !stored.Source.Policies().AllowProcessing() {
		return fmt.Errorf("source %q no longer allows processing", rawSourceID)
	}
	return nil
}

func (u *Process) loadArtifactTexts(ctx context.Context, extraction *domainsourceextraction.Extraction) (map[string]string, error) {
	texts := make(map[string]string, len(extraction.Segments()))
	if extraction.ArtifactRef() == "" {
		return texts, nil
	}
	content, err := u.files.Open(ctx, extraction.ArtifactRef())
	if err != nil {
		return nil, fmt.Errorf("open extraction artifact %q: %w", extraction.ArtifactRef(), err)
	}
	defer func() { _ = content.Close() }()
	data, err := io.ReadAll(io.LimitReader(content, 32<<20))
	if err != nil {
		return nil, fmt.Errorf("read extraction artifact %q: %w", extraction.ArtifactRef(), err)
	}
	var artifact struct {
		Segments []struct {
			ID   string `json:"id"`
			Text string `json:"text"`
		} `json:"segments"`
	}
	if err := json.Unmarshal(data, &artifact); err != nil {
		return nil, fmt.Errorf("decode extraction artifact %q: %w", extraction.ArtifactRef(), err)
	}
	for _, segment := range artifact.Segments {
		texts[segment.ID] = segment.Text
	}
	return texts, nil
}

func buildPromptContent(segments []loadedSegment) string {
	var builder strings.Builder
	for _, segment := range segments {
		if builder.Len() >= maxPromptChars {
			break
		}
		header := fmt.Sprintf("[extraction=%s segment=%s kind=%s page=%d slide=%d paragraph=%d]\n",
			segment.extractionID, segment.segmentID, segment.kind,
			segment.pageStart, segment.slideStart, segment.paragraphStart,
		)
		text := segment.text
		if strings.TrimSpace(text) == "" {
			text = segment.preview
		}
		text = truncateRunes(text, maxSegmentRunes)
		builder.WriteString(header)
		builder.WriteString(text)
		builder.WriteString("\n\n")
	}
	return builder.String()
}

func truncateRunes(text string, max int) string {
	text = strings.TrimSpace(text)
	if max < 1 || utf8.RuneCountInString(text) <= max {
		return text
	}
	return string([]rune(text)[:max])
}

type modelOutput struct {
	Findings []struct {
		Kind   string `json:"kind"`
		Title  string `json:"title"`
		Detail string `json:"detail"`
	} `json:"findings"`
	Evidence []struct {
		Claim        string `json:"claim"`
		ExtractionID string `json:"extraction_id"`
		SegmentID    string `json:"segment_id"`
	} `json:"evidence"`
}

// buildResult turns the structured model answer into validated domain
// objects. Unknown segment references are refused: evidence must point at a
// segment that was actually given to the model.
func (u *Process) buildResult(ctx context.Context, structured []byte, segments []loadedSegment) ([]domainsourceanalysis.Finding, []domainsourceanalysis.Evidence, error) {
	var output modelOutput
	if err := json.Unmarshal(structured, &output); err != nil {
		return nil, nil, customerrors.Conflict("ai_invalid_output", "the model output did not match the analysis format")
	}
	if len(output.Findings) == 0 {
		return nil, nil, customerrors.Conflict("ai_invalid_output", "the model returned no findings")
	}

	byKey := make(map[string]loadedSegment, len(segments))
	for _, segment := range segments {
		byKey[segment.extractionID+"\x00"+segment.segmentID] = segment
	}

	findings := make([]domainsourceanalysis.Finding, 0, len(output.Findings))
	for _, raw := range output.Findings {
		id, err := u.ids.NewID(ctx)
		if err != nil {
			return nil, nil, customerrors.Wrap(err, customerrors.KindInternal, "source_finding_id_generation_failed", "finding id could not be made")
		}
		finding, err := domainsourceanalysis.NewFinding(domainsourceanalysis.FindingInput{
			ID:     id,
			Kind:   domainsourceanalysis.FindingKind(strings.TrimSpace(raw.Kind)),
			Title:  raw.Title,
			Detail: raw.Detail,
		})
		if err != nil {
			return nil, nil, customerrors.Conflict("ai_invalid_output", "the model returned an invalid finding")
		}
		findings = append(findings, finding)
	}

	evidence := make([]domainsourceanalysis.Evidence, 0, len(output.Evidence))
	for _, raw := range output.Evidence {
		key := strings.TrimSpace(raw.ExtractionID) + "\x00" + strings.TrimSpace(raw.SegmentID)
		segment, ok := byKey[key]
		if !ok {
			return nil, nil, customerrors.Conflict("ai_invalid_evidence", "the model referenced a segment that was not analysed")
		}
		id, err := u.ids.NewID(ctx)
		if err != nil {
			return nil, nil, customerrors.Wrap(err, customerrors.KindInternal, "source_evidence_id_generation_failed", "evidence id could not be made")
		}
		item, err := domainsourceanalysis.NewEvidence(domainsourceanalysis.EvidenceInput{
			ID:             id,
			ExtractionID:   segment.extractionID,
			SegmentID:      segment.segmentID,
			Claim:          raw.Claim,
			TextHash:       segment.textHash,
			Preview:        segment.preview,
			PageStart:      segment.pageStart,
			PageEnd:        segment.pageEnd,
			SlideStart:     segment.slideStart,
			SlideEnd:       segment.slideEnd,
			ParagraphStart: segment.paragraphStart,
			ParagraphEnd:   segment.paragraphEnd,
			CharStart:      segment.charStart,
			CharEnd:        segment.charEnd,
		})
		if err != nil {
			return nil, nil, customerrors.Conflict("ai_invalid_output", "the model returned invalid evidence")
		}
		evidence = append(evidence, item)
	}
	return findings, evidence, nil
}

func (u *Process) recordFailure(ctx context.Context, stored outbound.StoredSourceAnalysis, cause error) (inbound.SourceAnalysisView, error) {
	analysis := stored.Analysis
	if analysis.IsTerminal() {
		return analysisView(analysis), nil
	}
	reason := truncateRunes(cause.Error(), maxFailureRunes)
	if reason == "" {
		reason = "source analysis failed"
	}
	if err := analysis.Fail(reason, maxTime(u.clock().UTC(), analysis.CreatedAt())); err != nil {
		return inbound.SourceAnalysisView{}, customerrors.Wrap(err, customerrors.KindConflict, "source_analysis_failure_conflict", "source analysis could not record the failure")
	}
	if err := saveAnalysis(ctx, u.analyses, stored); err != nil {
		return inbound.SourceAnalysisView{}, err
	}
	return analysisView(analysis), nil
}
