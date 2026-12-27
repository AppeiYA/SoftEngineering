package sourceextraction

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	domainreferencesource "github.com/seplatform/backend/internal/domain/referencesource"
	domainsourceextraction "github.com/seplatform/backend/internal/domain/sourceextraction"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

const (
	artifactContentType = "application/json"
	maxPreviewRunes     = 500
	maxFailureRunes     = 2000
)

// Process runs one extraction attempt from bytes to stored segments. It is the
// worker-side command; it is idempotent for terminal extractions.
type Process struct {
	sources     outbound.ReferenceSourceRepository
	extractions outbound.SourceExtractionRepository
	files       outbound.FileStorage
	extractor   outbound.DocumentExtractor
	clock       func() time.Time
}

var _ inbound.SourceExtractionProcessor = (*Process)(nil)

// NewProcess builds the use case.
func NewProcess(
	sources outbound.ReferenceSourceRepository,
	extractions outbound.SourceExtractionRepository,
	files outbound.FileStorage,
	extractor outbound.DocumentExtractor,
	clock func() time.Time,
) *Process {
	return &Process{sources: sources, extractions: extractions, files: files, extractor: extractor, clock: clock}
}

// Process loads the extraction, moves it to running, parses the exact asset and
// records success or failure. Parse and storage failures are stored on the
// aggregate instead of leaving it running forever.
func (u *Process) Process(ctx context.Context, in inbound.ProcessSourceExtractionInput) (inbound.SourceExtractionView, error) {
	extractionID, err := domainsourceextraction.NewID(in.ExtractionID)
	if err != nil {
		return inbound.SourceExtractionView{}, err
	}
	stored, err := loadExtraction(ctx, u.extractions, extractionID)
	if err != nil {
		return inbound.SourceExtractionView{}, err
	}
	// The worker runs as a trusted background job and passes no actor. A
	// request from a user must own the source, even for a terminal extraction.
	if in.Actor.UserID != "" {
		if err := requireExtractionOwner(ctx, u.sources, stored.Extraction, in.Actor); err != nil {
			return inbound.SourceExtractionView{}, err
		}
	}
	if stored.Extraction.IsTerminal() {
		return extractionView(stored.Extraction, true), nil
	}
	if stored.Extraction.IsPending() {
		if err := stored.Extraction.MarkRunning(u.clock().UTC()); err != nil {
			return inbound.SourceExtractionView{}, err
		}
		if err := saveExtraction(ctx, u.extractions, stored); err != nil {
			return inbound.SourceExtractionView{}, err
		}
		stored, err = loadExtraction(ctx, u.extractions, extractionID)
		if err != nil {
			return inbound.SourceExtractionView{}, err
		}
	}

	view, runErr := u.run(ctx, stored)
	if runErr == nil {
		return view, nil
	}
	// run may have already moved the aggregate to a terminal state before a
	// persistence error; in that case do not pretend the write succeeded.
	if stored.Extraction.IsTerminal() {
		return inbound.SourceExtractionView{}, runErr
	}
	return u.recordFailure(ctx, stored, runErr)
}

func (u *Process) run(ctx context.Context, stored outbound.StoredSourceExtraction) (inbound.SourceExtractionView, error) {
	extraction := stored.Extraction

	sourceID, err := domainreferencesource.NewID(extraction.SourceID().String())
	if err != nil {
		return inbound.SourceExtractionView{}, fmt.Errorf("source id: %w", err)
	}
	sourceStored, err := u.sources.FindByID(ctx, sourceID)
	if err != nil {
		if errors.Is(err, outbound.ErrReferenceSourceNotFound) {
			return inbound.SourceExtractionView{}, fmt.Errorf("reference source %q was not found", sourceID.String())
		}
		return inbound.SourceExtractionView{}, fmt.Errorf("load reference source: %w", err)
	}
	if sourceStored.Source == nil {
		return inbound.SourceExtractionView{}, fmt.Errorf("reference source %q was not found", sourceID.String())
	}
	source := sourceStored.Source
	assetID, err := domainreferencesource.NewAssetID(extraction.AssetID().String())
	if err != nil {
		return inbound.SourceExtractionView{}, fmt.Errorf("asset id: %w", err)
	}
	asset, err := source.Asset(assetID)
	if err != nil {
		return inbound.SourceExtractionView{}, fmt.Errorf("source asset: %w", err)
	}
	if asset.Checksum() != extraction.AssetChecksum() {
		return inbound.SourceExtractionView{}, fmt.Errorf("asset checksum changed since extraction started")
	}
	if !source.Policies().AllowProcessing() {
		return inbound.SourceExtractionView{}, fmt.Errorf("this reference source does not allow processing")
	}

	content, err := u.files.Open(ctx, asset.StorageKey())
	if err != nil {
		return inbound.SourceExtractionView{}, fmt.Errorf("open source asset: %w", err)
	}
	defer func() { _ = content.Close() }()
	result, extractErr := u.extractor.Extract(ctx, outbound.ExtractInput{
		SourceID:         extraction.SourceID().String(),
		AssetID:          extraction.AssetID().String(),
		OriginalFilename: asset.OriginalFilename(),
		ContentType:      asset.ContentType(),
		Checksum:         asset.Checksum(),
		Content:          content,
	})
	if extractErr != nil {
		return inbound.SourceExtractionView{}, fmt.Errorf("extract source asset: %w", extractErr)
	}

	segments, artifactSegments, err := buildOutput(extraction.ID().String(), result)
	if err != nil {
		return inbound.SourceExtractionView{}, err
	}
	artifact := extractionArtifact{
		ExtractionID:  extraction.ID().String(),
		SourceID:      extraction.SourceID().String(),
		AssetID:       extraction.AssetID().String(),
		AssetChecksum: extraction.AssetChecksum(),
		ParserName:    result.ParserName,
		ParserVersion: result.ParserVersion,
		Segments:      artifactSegments,
	}
	data, err := json.Marshal(artifact)
	if err != nil {
		return inbound.SourceExtractionView{}, fmt.Errorf("encode extraction artifact: %w", err)
	}
	artifactRef := artifactKey(extraction.ID().String())
	if _, err := u.files.Put(ctx, artifactRef, bytes.NewReader(data), artifactContentType); err != nil {
		return inbound.SourceExtractionView{}, fmt.Errorf("store extraction artifact: %w", err)
	}

	if err := extraction.Succeed(segments, artifactRef, result.ParserName, result.ParserVersion, u.clock().UTC()); err != nil {
		return inbound.SourceExtractionView{}, err
	}
	if err := saveExtraction(ctx, u.extractions, stored); err != nil {
		return inbound.SourceExtractionView{}, err
	}
	return extractionView(extraction, true), nil
}

func (u *Process) recordFailure(ctx context.Context, stored outbound.StoredSourceExtraction, cause error) (inbound.SourceExtractionView, error) {
	if stored.Extraction.IsTerminal() {
		return extractionView(stored.Extraction, true), nil
	}
	reason := truncateRunes(cause.Error(), maxFailureRunes)
	if err := stored.Extraction.Fail(reason, u.clock().UTC()); err != nil {
		return inbound.SourceExtractionView{}, customerrors.Wrap(err, customerrors.KindConflict, "source_extraction_failure_conflict", "source extraction could not record the failure")
	}
	if err := saveExtraction(ctx, u.extractions, stored); err != nil {
		return inbound.SourceExtractionView{}, err
	}
	return extractionView(stored.Extraction, true), nil
}

type artifactSegment struct {
	ID             string `json:"id"`
	ParentID       string `json:"parent_id,omitempty"`
	Kind           string `json:"kind"`
	Label          string `json:"label,omitempty"`
	PageStart      int    `json:"page_start,omitempty"`
	PageEnd        int    `json:"page_end,omitempty"`
	SlideStart     int    `json:"slide_start,omitempty"`
	SlideEnd       int    `json:"slide_end,omitempty"`
	ChapterLabel   string `json:"chapter_label,omitempty"`
	SectionLabel   string `json:"section_label,omitempty"`
	ParagraphStart int    `json:"paragraph_start,omitempty"`
	ParagraphEnd   int    `json:"paragraph_end,omitempty"`
	CharStart      int    `json:"char_start,omitempty"`
	CharEnd        int    `json:"char_end,omitempty"`
	Order          int    `json:"order"`
	TextHash       string `json:"text_hash"`
	Text           string `json:"text"`
}

type extractionArtifact struct {
	ExtractionID  string            `json:"extraction_id"`
	SourceID      string            `json:"source_id"`
	AssetID       string            `json:"asset_id"`
	AssetChecksum string            `json:"asset_checksum"`
	ParserName    string            `json:"parser_name"`
	ParserVersion string            `json:"parser_version"`
	Segments      []artifactSegment `json:"segments"`
}

func artifactKey(extractionID string) string {
	return "extractions/" + extractionID + ".json"
}

func buildOutput(extractionID string, result outbound.ExtractResult) ([]domainsourceextraction.Segment, []artifactSegment, error) {
	if len(result.Segments) == 0 {
		return nil, nil, fmt.Errorf("extraction produced no segments")
	}
	segments := make([]domainsourceextraction.Segment, 0, len(result.Segments))
	artifacts := make([]artifactSegment, 0, len(result.Segments))
	for i, raw := range result.Segments {
		order := i + 1
		id := fmt.Sprintf("seg-%d", order)
		hash := textHash(raw.Text)
		preview := preview(raw.Text, maxPreviewRunes)
		segment, err := domainsourceextraction.NewSegment(domainsourceextraction.SegmentInput{
			ID:             id,
			ParentID:       "",
			Kind:           domainsourceextraction.SegmentKind(raw.Kind),
			Label:          raw.Label,
			PageStart:      raw.PageStart,
			PageEnd:        raw.PageEnd,
			SlideStart:     raw.SlideStart,
			SlideEnd:       raw.SlideEnd,
			ChapterLabel:   raw.ChapterLabel,
			SectionLabel:   raw.SectionLabel,
			ParagraphStart: raw.ParagraphStart,
			ParagraphEnd:   raw.ParagraphEnd,
			CharStart:      raw.CharStart,
			CharEnd:        raw.CharEnd,
			Order:          order,
			TextHash:       hash,
			Preview:        preview,
		})
		if err != nil {
			return nil, nil, customerrors.Wrap(err, customerrors.KindInternal, "source_extraction_segment_invalid", "extracted segment is invalid")
		}
		segments = append(segments, segment)
		artifacts = append(artifacts, artifactSegment{
			ID:             id,
			Kind:           raw.Kind,
			Label:          raw.Label,
			PageStart:      raw.PageStart,
			PageEnd:        raw.PageEnd,
			SlideStart:     raw.SlideStart,
			SlideEnd:       raw.SlideEnd,
			ChapterLabel:   raw.ChapterLabel,
			SectionLabel:   raw.SectionLabel,
			ParagraphStart: raw.ParagraphStart,
			ParagraphEnd:   raw.ParagraphEnd,
			CharStart:      raw.CharStart,
			CharEnd:        raw.CharEnd,
			Order:          order,
			TextHash:       hash,
			Text:           raw.Text,
		})
	}
	if extractionID == "" {
		return nil, nil, fmt.Errorf("extraction id must be set")
	}
	return segments, artifacts, nil
}

func textHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func preview(text string, max int) string {
	text = strings.TrimSpace(text)
	if max < 1 || utf8.RuneCountInString(text) <= max {
		return text
	}
	return string([]rune(text)[:max])
}

func truncateRunes(text string, max int) string {
	text = strings.TrimSpace(text)
	if max < 1 || utf8.RuneCountInString(text) <= max {
		return text
	}
	return string([]rune(text)[:max])
}
