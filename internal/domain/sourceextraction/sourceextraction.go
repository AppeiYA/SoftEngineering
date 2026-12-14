// Package sourceextraction holds the SourceExtraction aggregate: one attempt
// to turn the bytes of a reference asset into ordered document segments with
// precise locators.
//
// Extraction is separate from ReferenceSource because it is repeatable,
// versioned, can fail, and is tied to one exact asset checksum and parser
// version. The extracted text itself lives in object storage; this package
// keeps locators, hashes and short previews.
package sourceextraction

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/seplatform/backend/internal/shared/customerrors"
)

const (
	maxIDRunes            = 100
	maxChecksumRunes      = 128
	maxParserNameRunes    = 100
	maxParserVersionRunes = 50
	maxArtifactRefRunes   = 1000
	maxFailureRunes       = 2000
	maxLabelRunes         = 300
	maxPreviewRunes       = 500
)

// ID identifies one extraction attempt.
type ID struct {
	value string
}

// NewID builds an extraction ID.
func NewID(raw string) (ID, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxIDRunes {
		return ID{}, customerrors.Invalid("source_extraction_id_invalid", "source extraction id must be 1 to 100 characters")
	}
	return ID{value: value}, nil
}

// String returns the raw value.
func (id ID) String() string { return id.value }

// IsZero reports whether the ID is not set.
func (id ID) IsZero() bool { return id.value == "" }

// Equals compares two IDs.
func (id ID) Equals(other ID) bool { return id.value == other.value }

// SourceID identifies the reference source an extraction belongs to.
type SourceID struct {
	value string
}

// NewSourceID builds a source ID reference.
func NewSourceID(raw string) (SourceID, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxIDRunes {
		return SourceID{}, customerrors.Invalid("source_extraction_source_id_invalid", "source id must be 1 to 100 characters")
	}
	return SourceID{value: value}, nil
}

// String returns the raw value.
func (id SourceID) String() string { return id.value }

// IsZero reports whether the ID is not set.
func (id SourceID) IsZero() bool { return id.value == "" }

// AssetID identifies the exact uploaded file that was processed.
type AssetID struct {
	value string
}

// NewAssetID builds an asset ID reference.
func NewAssetID(raw string) (AssetID, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxIDRunes {
		return AssetID{}, customerrors.Invalid("source_extraction_asset_id_invalid", "asset id must be 1 to 100 characters")
	}
	return AssetID{value: value}, nil
}

// String returns the raw value.
func (id AssetID) String() string { return id.value }

// IsZero reports whether the ID is not set.
func (id AssetID) IsZero() bool { return id.value == "" }

// Status is the lifecycle state of an extraction attempt.
type Status string

const (
	StatusPending    Status = "pending"
	StatusRunning    Status = "running"
	StatusSucceeded  Status = "succeeded"
	StatusFailed     Status = "failed"
	StatusSuperseded Status = "superseded"
)

// IsValid reports whether the status is known.
func (s Status) IsValid() bool {
	switch s {
	case StatusPending, StatusRunning, StatusSucceeded, StatusFailed, StatusSuperseded:
		return true
	default:
		return false
	}
}

// SegmentKind is the document structure a segment came from.
type SegmentKind string

const (
	SegmentPage      SegmentKind = "page"
	SegmentChapter   SegmentKind = "chapter"
	SegmentSlide     SegmentKind = "slide"
	SegmentSection   SegmentKind = "section"
	SegmentParagraph SegmentKind = "paragraph"
)

// IsValid reports whether the segment kind is known.
func (k SegmentKind) IsValid() bool {
	switch k {
	case SegmentPage, SegmentChapter, SegmentSlide, SegmentSection, SegmentParagraph:
		return true
	default:
		return false
	}
}

// Segment is one ordered, located piece of extracted content.
type Segment struct {
	id             string
	parentID       string
	kind           SegmentKind
	label          string
	pageStart      int
	pageEnd        int
	slideStart     int
	slideEnd       int
	chapterLabel   string
	sectionLabel   string
	paragraphStart int
	paragraphEnd   int
	charStart      int
	charEnd        int
	order          int
	textHash       string
	preview        string
}

// SegmentInput is the validated data needed to build one segment.
type SegmentInput struct {
	ID             string
	ParentID       string
	Kind           SegmentKind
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

// NewSegment validates and builds a segment.
func NewSegment(in SegmentInput) (Segment, error) {
	id := strings.TrimSpace(in.ID)
	if id == "" || utf8.RuneCountInString(id) > maxIDRunes {
		return Segment{}, customerrors.Invalid("source_segment_id_invalid", "segment id must be 1 to 100 characters")
	}
	if !in.Kind.IsValid() {
		return Segment{}, customerrors.Invalid("source_segment_kind_invalid", "segment kind is not known")
	}
	if in.Order < 1 {
		return Segment{}, customerrors.Invalid("source_segment_order_invalid", "segment order must be 1 or more")
	}
	if in.PageStart < 0 || in.PageEnd < 0 || in.SlideStart < 0 || in.SlideEnd < 0 ||
		in.ParagraphStart < 0 || in.ParagraphEnd < 0 || in.CharStart < 0 || in.CharEnd < 0 {
		return Segment{}, customerrors.Invalid("source_segment_locator_invalid", "segment locators cannot be negative")
	}
	if in.PageEnd != 0 && in.PageEnd < in.PageStart {
		return Segment{}, customerrors.Invalid("source_segment_locator_invalid", "segment page range is backwards")
	}
	if in.SlideEnd != 0 && in.SlideEnd < in.SlideStart {
		return Segment{}, customerrors.Invalid("source_segment_locator_invalid", "segment slide range is backwards")
	}
	if in.ParagraphEnd != 0 && in.ParagraphEnd < in.ParagraphStart {
		return Segment{}, customerrors.Invalid("source_segment_locator_invalid", "segment paragraph range is backwards")
	}
	if in.CharEnd != 0 && in.CharEnd < in.CharStart {
		return Segment{}, customerrors.Invalid("source_segment_locator_invalid", "segment character range is backwards")
	}
	if utf8.RuneCountInString(in.Label) > maxLabelRunes ||
		utf8.RuneCountInString(in.ChapterLabel) > maxLabelRunes ||
		utf8.RuneCountInString(in.SectionLabel) > maxLabelRunes {
		return Segment{}, customerrors.Invalid("source_segment_label_invalid", "segment label is too long")
	}
	hash := strings.TrimSpace(in.TextHash)
	if hash == "" || utf8.RuneCountInString(hash) > maxChecksumRunes {
		return Segment{}, customerrors.Invalid("source_segment_hash_invalid", "segment text hash must be 1 to 128 characters")
	}
	preview := strings.TrimSpace(in.Preview)
	if utf8.RuneCountInString(preview) > maxPreviewRunes {
		return Segment{}, customerrors.Invalid("source_segment_preview_invalid", "segment preview must be at most 500 characters")
	}
	return Segment{
		id:             id,
		parentID:       strings.TrimSpace(in.ParentID),
		kind:           in.Kind,
		label:          strings.TrimSpace(in.Label),
		pageStart:      in.PageStart,
		pageEnd:        in.PageEnd,
		slideStart:     in.SlideStart,
		slideEnd:       in.SlideEnd,
		chapterLabel:   strings.TrimSpace(in.ChapterLabel),
		sectionLabel:   strings.TrimSpace(in.SectionLabel),
		paragraphStart: in.ParagraphStart,
		paragraphEnd:   in.ParagraphEnd,
		charStart:      in.CharStart,
		charEnd:        in.CharEnd,
		order:          in.Order,
		textHash:       hash,
		preview:        preview,
	}, nil
}

// RestoreSegment rebuilds a segment from stored data.
func RestoreSegment(in SegmentInput) (Segment, error) {
	segment, err := NewSegment(in)
	if err != nil {
		return Segment{}, customerrors.Internal("source_segment_invalid_state", "stored segment is invalid")
	}
	return segment, nil
}

// ID returns the segment id.
func (s Segment) ID() string { return s.id }

// ParentID returns the parent segment id, if any.
func (s Segment) ParentID() string { return s.parentID }

// Kind returns the segment kind.
func (s Segment) Kind() SegmentKind { return s.kind }

// Label returns the human label.
func (s Segment) Label() string { return s.label }

// PageStart returns the first page.
func (s Segment) PageStart() int { return s.pageStart }

// PageEnd returns the last page.
func (s Segment) PageEnd() int { return s.pageEnd }

// SlideStart returns the first slide.
func (s Segment) SlideStart() int { return s.slideStart }

// SlideEnd returns the last slide.
func (s Segment) SlideEnd() int { return s.slideEnd }

// ChapterLabel returns the chapter label.
func (s Segment) ChapterLabel() string { return s.chapterLabel }

// SectionLabel returns the section label.
func (s Segment) SectionLabel() string { return s.sectionLabel }

// ParagraphStart returns the first paragraph.
func (s Segment) ParagraphStart() int { return s.paragraphStart }

// ParagraphEnd returns the last paragraph.
func (s Segment) ParagraphEnd() int { return s.paragraphEnd }

// CharStart returns the first character offset.
func (s Segment) CharStart() int { return s.charStart }

// CharEnd returns the last character offset.
func (s Segment) CharEnd() int { return s.charEnd }

// Order returns the 1-based order.
func (s Segment) Order() int { return s.order }

// TextHash returns the hash of the full segment text.
func (s Segment) TextHash() string { return s.textHash }

// Preview returns the short preview.
func (s Segment) Preview() string { return s.preview }

// Extraction is the aggregate root for one extraction attempt.
type Extraction struct {
	id            ID
	sourceID      SourceID
	assetID       AssetID
	assetChecksum string
	number        int
	status        Status
	parserName    string
	parserVersion string
	artifactRef   string
	failureReason string
	segments      []Segment
	startedAt     time.Time
	finishedAt    time.Time
	createdAt     time.Time
	updatedAt     time.Time
}

// NewExtraction builds a pending extraction attempt.
func NewExtraction(id ID, sourceID SourceID, assetID AssetID, assetChecksum string, number int, now time.Time) (*Extraction, error) {
	if id.IsZero() {
		return nil, customerrors.Invalid("source_extraction_id_invalid", "source extraction id must be set")
	}
	if sourceID.IsZero() {
		return nil, customerrors.Invalid("source_extraction_source_id_invalid", "source id must be set")
	}
	if assetID.IsZero() {
		return nil, customerrors.Invalid("source_extraction_asset_id_invalid", "asset id must be set")
	}
	checksum := strings.TrimSpace(assetChecksum)
	if checksum == "" || utf8.RuneCountInString(checksum) > maxChecksumRunes {
		return nil, customerrors.Invalid("source_extraction_checksum_invalid", "asset checksum must be 1 to 128 characters")
	}
	if number < 1 {
		return nil, customerrors.Invalid("source_extraction_number_invalid", "extraction number must be 1 or more")
	}
	if now.IsZero() {
		return nil, customerrors.Invalid("source_extraction_timestamp_invalid", "extraction time must be set")
	}
	return &Extraction{
		id:            id,
		sourceID:      sourceID,
		assetID:       assetID,
		assetChecksum: checksum,
		number:        number,
		status:        StatusPending,
		segments:      []Segment{},
		createdAt:     now.UTC(),
		updatedAt:     now.UTC(),
	}, nil
}

// RestoreExtraction rebuilds an extraction and checks its stored invariants.
func RestoreExtraction(
	id ID,
	sourceID SourceID,
	assetID AssetID,
	assetChecksum string,
	number int,
	status Status,
	parserName, parserVersion, artifactRef, failureReason string,
	segments []Segment,
	startedAt, finishedAt, createdAt, updatedAt time.Time,
) (*Extraction, error) {
	if id.IsZero() || sourceID.IsZero() || assetID.IsZero() {
		return nil, customerrors.Internal("source_extraction_invalid_state", "stored extraction identity is incomplete")
	}
	if strings.TrimSpace(assetChecksum) == "" || utf8.RuneCountInString(assetChecksum) > maxChecksumRunes {
		return nil, customerrors.Internal("source_extraction_invalid_state", "stored extraction checksum is invalid")
	}
	if number < 1 {
		return nil, customerrors.Internal("source_extraction_invalid_state", "stored extraction number is invalid")
	}
	if !status.IsValid() {
		return nil, customerrors.Internal("source_extraction_invalid_state", "stored extraction status is not known")
	}
	if createdAt.IsZero() || updatedAt.IsZero() || updatedAt.Before(createdAt) {
		return nil, customerrors.Internal("source_extraction_invalid_state", "stored extraction times are invalid")
	}
	if status == StatusSucceeded {
		if strings.TrimSpace(parserName) == "" || strings.TrimSpace(parserVersion) == "" {
			return nil, customerrors.Internal("source_extraction_invalid_state", "a succeeded extraction needs parser details")
		}
		if strings.TrimSpace(artifactRef) == "" {
			return nil, customerrors.Internal("source_extraction_invalid_state", "a succeeded extraction needs an artifact")
		}
	}
	if status == StatusFailed && strings.TrimSpace(failureReason) == "" {
		return nil, customerrors.Internal("source_extraction_invalid_state", "a failed extraction needs a reason")
	}
	if status == StatusFailed && finishedAt.IsZero() {
		return nil, customerrors.Internal("source_extraction_invalid_state", "a failed extraction needs a finish time")
	}
	if status == StatusSucceeded && finishedAt.IsZero() {
		return nil, customerrors.Internal("source_extraction_invalid_state", "a succeeded extraction needs a finish time")
	}
	if !startedAt.IsZero() && startedAt.Before(createdAt) {
		return nil, customerrors.Internal("source_extraction_invalid_state", "stored extraction started before creation")
	}
	if !finishedAt.IsZero() && finishedAt.Before(createdAt) {
		return nil, customerrors.Internal("source_extraction_invalid_state", "stored extraction finished before creation")
	}

	stored := make([]Segment, len(segments))
	copy(stored, segments)
	seen := make(map[string]struct{}, len(stored))
	for i, s := range stored {
		if s.ID() == "" {
			return nil, customerrors.Internal("source_extraction_invalid_state", "stored segment id is empty")
		}
		if _, exists := seen[s.ID()]; exists {
			return nil, customerrors.Internal("source_extraction_invalid_state", "stored extraction has duplicate segment ids")
		}
		seen[s.ID()] = struct{}{}
		if s.Order() != i+1 {
			return nil, customerrors.Internal("source_extraction_invalid_state", "stored segments must have contiguous orders from 1")
		}
	}

	return &Extraction{
		id:            id,
		sourceID:      sourceID,
		assetID:       assetID,
		assetChecksum: assetChecksum,
		number:        number,
		status:        status,
		parserName:    strings.TrimSpace(parserName),
		parserVersion: strings.TrimSpace(parserVersion),
		artifactRef:   strings.TrimSpace(artifactRef),
		failureReason: strings.TrimSpace(failureReason),
		segments:      stored,
		startedAt:     startedAt.UTC(),
		finishedAt:    finishedAt.UTC(),
		createdAt:     createdAt.UTC(),
		updatedAt:     updatedAt.UTC(),
	}, nil
}

// ID returns the extraction id.
func (e *Extraction) ID() ID { return e.id }

// SourceID returns the source id.
func (e *Extraction) SourceID() SourceID { return e.sourceID }

// AssetID returns the exact asset id.
func (e *Extraction) AssetID() AssetID { return e.assetID }

// AssetChecksum returns the exact asset checksum.
func (e *Extraction) AssetChecksum() string { return e.assetChecksum }

// Number returns the extraction number.
func (e *Extraction) Number() int { return e.number }

// Status returns the status.
func (e *Extraction) Status() Status { return e.status }

// ParserName returns the parser name.
func (e *Extraction) ParserName() string { return e.parserName }

// ParserVersion returns the parser version.
func (e *Extraction) ParserVersion() string { return e.parserVersion }

// ArtifactRef returns the storage reference for full extracted content.
func (e *Extraction) ArtifactRef() string { return e.artifactRef }

// FailureReason returns the failure reason.
func (e *Extraction) FailureReason() string { return e.failureReason }

// StartedAt returns the start time, or zero.
func (e *Extraction) StartedAt() time.Time { return e.startedAt }

// FinishedAt returns the finish time, or zero.
func (e *Extraction) FinishedAt() time.Time { return e.finishedAt }

// CreatedAt returns the create time.
func (e *Extraction) CreatedAt() time.Time { return e.createdAt }

// UpdatedAt returns the last change time.
func (e *Extraction) UpdatedAt() time.Time { return e.updatedAt }

// Segments returns a copy of the ordered segments.
func (e *Extraction) Segments() []Segment {
	out := make([]Segment, len(e.segments))
	copy(out, e.segments)
	return out
}

// SegmentCount returns the number of segments.
func (e *Extraction) SegmentCount() int { return len(e.segments) }

// IsPending reports whether the extraction has not started.
func (e *Extraction) IsPending() bool { return e.status == StatusPending }

// IsRunning reports whether the extraction is in progress.
func (e *Extraction) IsRunning() bool { return e.status == StatusRunning }

// IsSucceeded reports whether the extraction completed.
func (e *Extraction) IsSucceeded() bool { return e.status == StatusSucceeded }

// IsFailed reports whether the extraction failed.
func (e *Extraction) IsFailed() bool { return e.status == StatusFailed }

// IsSuperseded reports whether a newer extraction replaced this one.
func (e *Extraction) IsSuperseded() bool { return e.status == StatusSuperseded }

// IsTerminal reports whether no further work will run.
func (e *Extraction) IsTerminal() bool {
	return e.status == StatusSucceeded || e.status == StatusFailed || e.status == StatusSuperseded
}

// MarkRunning moves a pending extraction into progress.
func (e *Extraction) MarkRunning(now time.Time) error {
	if !e.IsPending() {
		return customerrors.Conflict("source_extraction_state_invalid", "only a pending extraction can start")
	}
	if now.IsZero() || now.UTC().Before(e.updatedAt) {
		return customerrors.Invalid("source_extraction_timestamp_invalid", "extraction change time is invalid")
	}
	e.status = StatusRunning
	e.startedAt = now.UTC()
	e.updatedAt = now.UTC()
	return nil
}

// Succeed records the extracted segments and the artifact that holds the full
// content.
func (e *Extraction) Succeed(segments []Segment, artifactRef, parserName, parserVersion string, now time.Time) error {
	if !e.IsRunning() {
		return customerrors.Conflict("source_extraction_state_invalid", "only a running extraction can succeed")
	}
	if now.IsZero() || now.UTC().Before(e.updatedAt) {
		return customerrors.Invalid("source_extraction_timestamp_invalid", "extraction change time is invalid")
	}
	artifactRef = strings.TrimSpace(artifactRef)
	if artifactRef == "" || utf8.RuneCountInString(artifactRef) > maxArtifactRefRunes {
		return customerrors.Invalid("source_extraction_artifact_invalid", "extraction artifact reference must be 1 to 1000 characters")
	}
	parserName = strings.TrimSpace(parserName)
	parserVersion = strings.TrimSpace(parserVersion)
	if parserName == "" || utf8.RuneCountInString(parserName) > maxParserNameRunes {
		return customerrors.Invalid("source_extraction_parser_invalid", "parser name must be 1 to 100 characters")
	}
	if parserVersion == "" || utf8.RuneCountInString(parserVersion) > maxParserVersionRunes {
		return customerrors.Invalid("source_extraction_parser_invalid", "parser version must be 1 to 50 characters")
	}

	stored := make([]Segment, len(segments))
	copy(stored, segments)
	seen := make(map[string]struct{}, len(stored))
	for i, s := range stored {
		if s.ID() == "" {
			return customerrors.Invalid("source_segment_id_invalid", "segment id must be set")
		}
		if _, exists := seen[s.ID()]; exists {
			return customerrors.Conflict("source_segment_duplicate", "segment ids must be unique within an extraction")
		}
		seen[s.ID()] = struct{}{}
		if s.Order() != i+1 {
			return customerrors.Invalid("source_segment_order_invalid", "segments must be ordered contiguously from 1")
		}
	}

	e.segments = stored
	e.artifactRef = artifactRef
	e.parserName = parserName
	e.parserVersion = parserVersion
	e.status = StatusSucceeded
	e.finishedAt = now.UTC()
	e.updatedAt = now.UTC()
	return nil
}

// Fail records a failure reason.
func (e *Extraction) Fail(reason string, now time.Time) error {
	if e.status != StatusPending && e.status != StatusRunning {
		return customerrors.Conflict("source_extraction_state_invalid", "only a pending or running extraction can fail")
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > maxFailureRunes {
		return customerrors.Invalid("source_extraction_failure_invalid", "failure reason must be 1 to 2000 characters")
	}
	if now.IsZero() || now.UTC().Before(e.updatedAt) {
		return customerrors.Invalid("source_extraction_timestamp_invalid", "extraction change time is invalid")
	}
	e.status = StatusFailed
	e.failureReason = reason
	e.finishedAt = now.UTC()
	e.updatedAt = now.UTC()
	return nil
}

// Supersede marks an older extraction as replaced by a newer one.
func (e *Extraction) Supersede(now time.Time) error {
	if e.IsSuperseded() {
		return nil
	}
	if now.IsZero() || now.UTC().Before(e.updatedAt) {
		return customerrors.Invalid("source_extraction_timestamp_invalid", "extraction change time is invalid")
	}
	e.status = StatusSuperseded
	e.updatedAt = now.UTC()
	return nil
}
