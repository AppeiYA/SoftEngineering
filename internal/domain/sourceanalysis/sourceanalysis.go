// Package sourceanalysis holds the SourceAnalysis aggregate: one structured,
// immutable-in-result reading of one or more exact extraction attempts.
//
// An analysis records what the model read and what it concluded. Every piece
// of evidence points at one exact segment of one declared extraction, with a
// snapshot of the segment text hash and locators at analysis time. The
// segment text itself stays in the extraction artifact, outside this package.
package sourceanalysis

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/seplatform/backend/internal/shared/customerrors"
)

const (
	maxIDRunes          = 100
	maxOwnerRunes       = 100
	maxFingerprintRunes = 128
	maxChecksumRunes    = 128
	maxParserNameRunes  = 100
	maxParserVersion    = 50
	maxPromptIDRunes    = 100
	maxProviderRunes    = 100
	maxModelRunes       = 200
	maxClaimRunes       = 1000
	maxTitleRunes       = 300
	maxDetailRunes      = 2000
	maxPreviewRunes     = 500
	maxFailureRunes     = 2000
)

// ID identifies one source analysis.
type ID struct {
	value string
}

// NewID builds an analysis ID.
func NewID(raw string) (ID, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxIDRunes {
		return ID{}, customerrors.Invalid("source_analysis_id_invalid", "source analysis id must be 1 to 100 characters")
	}
	return ID{value: value}, nil
}

// String returns the raw value.
func (id ID) String() string { return id.value }

// IsZero reports whether the ID is not set.
func (id ID) IsZero() bool { return id.value == "" }

// Status is the lifecycle state of one analysis.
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

// IsTerminal reports whether the status can no longer change.
func (s Status) IsTerminal() bool {
	return s == StatusSucceeded || s == StatusFailed || s == StatusSuperseded
}

// FindingKind is the kind of a structured finding.
type FindingKind string

const (
	FindingConcept      FindingKind = "concept"
	FindingTerminology  FindingKind = "terminology"
	FindingDifficulty   FindingKind = "difficulty"
	FindingPrerequisite FindingKind = "prerequisite"
	FindingTopic        FindingKind = "topic"
)

// IsValid reports whether the finding kind is known.
func (k FindingKind) IsValid() bool {
	switch k {
	case FindingConcept, FindingTerminology, FindingDifficulty, FindingPrerequisite, FindingTopic:
		return true
	default:
		return false
	}
}

// ExtractionRef is the exact extraction an analysis read, with the snapshot
// of its asset checksum and parser version at analysis time.
type ExtractionRef struct {
	ExtractionID  string
	SourceID      string
	AssetChecksum string
	ParserName    string
	ParserVersion string
}

// Finding is one structured note in the author's words.
type Finding struct {
	id     string
	kind   FindingKind
	title  string
	detail string
}

// FindingInput is the validated data needed to build one finding.
type FindingInput struct {
	ID     string
	Kind   FindingKind
	Title  string
	Detail string
}

// NewFinding validates and builds one finding.
func NewFinding(in FindingInput) (Finding, error) {
	id := strings.TrimSpace(in.ID)
	if id == "" || utf8.RuneCountInString(id) > maxIDRunes {
		return Finding{}, customerrors.Invalid("source_finding_id_invalid", "finding id must be 1 to 100 characters")
	}
	if !in.Kind.IsValid() {
		return Finding{}, customerrors.Invalid("source_finding_kind_invalid", "finding kind is not known")
	}
	title := strings.TrimSpace(in.Title)
	if title == "" || utf8.RuneCountInString(title) > maxTitleRunes {
		return Finding{}, customerrors.Invalid("source_finding_title_invalid", "finding title must be 1 to 300 characters")
	}
	detail := strings.TrimSpace(in.Detail)
	if detail == "" || utf8.RuneCountInString(detail) > maxDetailRunes {
		return Finding{}, customerrors.Invalid("source_finding_detail_invalid", "finding detail must be 1 to 2000 characters")
	}
	return Finding{id: id, kind: in.Kind, title: title, detail: detail}, nil
}

// ID returns the finding ID.
func (f Finding) ID() string { return f.id }

// Kind returns the finding kind.
func (f Finding) Kind() FindingKind { return f.kind }

// Title returns the finding title.
func (f Finding) Title() string { return f.title }

// Detail returns the finding detail.
func (f Finding) Detail() string { return f.detail }

// Evidence is one claim with an exact reference to one segment of one
// declared extraction, plus the segment snapshot at analysis time.
type Evidence struct {
	id             string
	extractionID   string
	segmentID      string
	claim          string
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

// EvidenceInput is the validated data needed to build one evidence item.
type EvidenceInput struct {
	ID             string
	ExtractionID   string
	SegmentID      string
	Claim          string
	TextHash       string
	Preview        string
	PageStart      int
	PageEnd        int
	SlideStart     int
	SlideEnd       int
	ParagraphStart int
	ParagraphEnd   int
	CharStart      int
	CharEnd        int
}

// NewEvidence validates and builds one evidence item.
func NewEvidence(in EvidenceInput) (Evidence, error) {
	id := strings.TrimSpace(in.ID)
	if id == "" || utf8.RuneCountInString(id) > maxIDRunes {
		return Evidence{}, customerrors.Invalid("source_evidence_id_invalid", "evidence id must be 1 to 100 characters")
	}
	extractionID := strings.TrimSpace(in.ExtractionID)
	if extractionID == "" || utf8.RuneCountInString(extractionID) > maxIDRunes {
		return Evidence{}, customerrors.Invalid("source_evidence_extraction_invalid", "evidence extraction id must be 1 to 100 characters")
	}
	segmentID := strings.TrimSpace(in.SegmentID)
	if segmentID == "" || utf8.RuneCountInString(segmentID) > maxIDRunes {
		return Evidence{}, customerrors.Invalid("source_evidence_segment_invalid", "evidence segment id must be 1 to 100 characters")
	}
	claim := strings.TrimSpace(in.Claim)
	if claim == "" || utf8.RuneCountInString(claim) > maxClaimRunes {
		return Evidence{}, customerrors.Invalid("source_evidence_claim_invalid", "evidence claim must be 1 to 1000 characters")
	}
	textHash := strings.TrimSpace(in.TextHash)
	if textHash == "" || utf8.RuneCountInString(textHash) > maxChecksumRunes {
		return Evidence{}, customerrors.Invalid("source_evidence_hash_invalid", "evidence text hash must be 1 to 128 characters")
	}
	if utf8.RuneCountInString(in.Preview) > maxPreviewRunes {
		return Evidence{}, customerrors.Invalid("source_evidence_preview_invalid", "evidence preview must be at most 500 characters")
	}
	if in.PageStart < 0 || in.PageEnd < 0 || in.SlideStart < 0 || in.SlideEnd < 0 ||
		in.ParagraphStart < 0 || in.ParagraphEnd < 0 || in.CharStart < 0 || in.CharEnd < 0 {
		return Evidence{}, customerrors.Invalid("source_evidence_locator_invalid", "evidence locators cannot be negative")
	}
	return Evidence{
		id:             id,
		extractionID:   extractionID,
		segmentID:      segmentID,
		claim:          claim,
		textHash:       textHash,
		preview:        in.Preview,
		pageStart:      in.PageStart,
		pageEnd:        in.PageEnd,
		slideStart:     in.SlideStart,
		slideEnd:       in.SlideEnd,
		paragraphStart: in.ParagraphStart,
		paragraphEnd:   in.ParagraphEnd,
		charStart:      in.CharStart,
		charEnd:        in.CharEnd,
	}, nil
}

// Accessors of one evidence item.
func (e Evidence) ID() string           { return e.id }
func (e Evidence) ExtractionID() string { return e.extractionID }
func (e Evidence) SegmentID() string    { return e.segmentID }
func (e Evidence) Claim() string        { return e.claim }
func (e Evidence) TextHash() string     { return e.textHash }
func (e Evidence) Preview() string      { return e.preview }
func (e Evidence) PageStart() int       { return e.pageStart }
func (e Evidence) PageEnd() int         { return e.pageEnd }
func (e Evidence) SlideStart() int      { return e.slideStart }
func (e Evidence) SlideEnd() int        { return e.slideEnd }
func (e Evidence) ParagraphStart() int  { return e.paragraphStart }
func (e Evidence) ParagraphEnd() int    { return e.paragraphEnd }
func (e Evidence) CharStart() int       { return e.charStart }
func (e Evidence) CharEnd() int         { return e.charEnd }

// Analysis is one structured reading of one or more exact extractions.
type Analysis struct {
	id               ID
	ownerID          string
	status           Status
	inputFingerprint string
	promptID         string
	promptVersion    int
	provider         string
	model            string
	failureReason    string
	extractions      []ExtractionRef
	findings         []Finding
	evidence         []Evidence
	startedAt        time.Time
	finishedAt       time.Time
	createdAt        time.Time
	updatedAt        time.Time
}

// NewAnalysis builds a pending analysis. refs must be non-empty and unique.
func NewAnalysis(id ID, ownerID, fingerprint, promptID string, promptVersion int, refs []ExtractionRef, createdAt time.Time) (*Analysis, error) {
	owner := strings.TrimSpace(ownerID)
	if owner == "" || utf8.RuneCountInString(owner) > maxOwnerRunes {
		return nil, customerrors.Invalid("source_analysis_owner_invalid", "analysis owner must be 1 to 100 characters")
	}
	fingerprint = strings.TrimSpace(fingerprint)
	if fingerprint == "" || utf8.RuneCountInString(fingerprint) > maxFingerprintRunes {
		return nil, customerrors.Invalid("source_analysis_fingerprint_invalid", "analysis input fingerprint must be 1 to 128 characters")
	}
	promptID = strings.TrimSpace(promptID)
	if promptID == "" || utf8.RuneCountInString(promptID) > maxPromptIDRunes {
		return nil, customerrors.Invalid("source_analysis_prompt_invalid", "analysis prompt id must be 1 to 100 characters")
	}
	if promptVersion < 1 {
		return nil, customerrors.Invalid("source_analysis_prompt_version_invalid", "analysis prompt version must be 1 or more")
	}
	if createdAt.IsZero() {
		return nil, customerrors.Invalid("source_analysis_time_invalid", "analysis creation time is required")
	}
	if id.IsZero() {
		return nil, customerrors.Invalid("source_analysis_id_invalid", "source analysis id is required")
	}
	checked, err := validateRefs(refs)
	if err != nil {
		return nil, err
	}
	return &Analysis{
		id:               id,
		ownerID:          owner,
		status:           StatusPending,
		inputFingerprint: fingerprint,
		promptID:         promptID,
		promptVersion:    promptVersion,
		extractions:      checked,
		createdAt:        createdAt,
		updatedAt:        createdAt,
	}, nil
}

// RestoreInput is the complete stored state of an analysis.
type RestoreInput struct {
	ID               ID
	OwnerID          string
	Status           Status
	InputFingerprint string
	PromptID         string
	PromptVersion    int
	Provider         string
	Model            string
	FailureReason    string
	Extractions      []ExtractionRef
	Findings         []Finding
	Evidence         []Evidence
	StartedAt        time.Time
	FinishedAt       time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// RestoreAnalysis rebuilds a stored analysis without re-applying lifecycle
// rules. Repository adapters use it.
func RestoreAnalysis(in RestoreInput) (*Analysis, error) {
	if !in.Status.IsValid() {
		return nil, customerrors.Invalid("source_analysis_status_invalid", "analysis status is not known")
	}
	checked, err := validateRefs(in.Extractions)
	if err != nil {
		return nil, err
	}
	return &Analysis{
		id:               in.ID,
		ownerID:          strings.TrimSpace(in.OwnerID),
		status:           in.Status,
		inputFingerprint: strings.TrimSpace(in.InputFingerprint),
		promptID:         strings.TrimSpace(in.PromptID),
		promptVersion:    in.PromptVersion,
		provider:         strings.TrimSpace(in.Provider),
		model:            strings.TrimSpace(in.Model),
		failureReason:    in.FailureReason,
		extractions:      checked,
		findings:         append([]Finding(nil), in.Findings...),
		evidence:         append([]Evidence(nil), in.Evidence...),
		startedAt:        in.StartedAt,
		finishedAt:       in.FinishedAt,
		createdAt:        in.CreatedAt,
		updatedAt:        in.UpdatedAt,
	}, nil
}

func validateRefs(refs []ExtractionRef) ([]ExtractionRef, error) {
	if len(refs) == 0 {
		return nil, customerrors.Invalid("source_analysis_extractions_required", "an analysis needs at least one extraction")
	}
	seen := make(map[string]bool, len(refs))
	out := make([]ExtractionRef, 0, len(refs))
	for _, ref := range refs {
		ref.ExtractionID = strings.TrimSpace(ref.ExtractionID)
		ref.SourceID = strings.TrimSpace(ref.SourceID)
		ref.AssetChecksum = strings.TrimSpace(ref.AssetChecksum)
		ref.ParserName = strings.TrimSpace(ref.ParserName)
		ref.ParserVersion = strings.TrimSpace(ref.ParserVersion)
		if ref.ExtractionID == "" || utf8.RuneCountInString(ref.ExtractionID) > maxIDRunes {
			return nil, customerrors.Invalid("source_analysis_extraction_invalid", "analysis extraction id must be 1 to 100 characters")
		}
		if seen[ref.ExtractionID] {
			return nil, customerrors.Invalid("source_analysis_extraction_duplicate", "an analysis cannot list the same extraction twice")
		}
		seen[ref.ExtractionID] = true
		if ref.SourceID == "" || utf8.RuneCountInString(ref.SourceID) > maxIDRunes {
			return nil, customerrors.Invalid("source_analysis_source_invalid", "analysis source id must be 1 to 100 characters")
		}
		if ref.AssetChecksum == "" || utf8.RuneCountInString(ref.AssetChecksum) > maxChecksumRunes {
			return nil, customerrors.Invalid("source_analysis_checksum_invalid", "analysis asset checksum must be 1 to 128 characters")
		}
		if ref.ParserName == "" || utf8.RuneCountInString(ref.ParserName) > maxParserNameRunes {
			return nil, customerrors.Invalid("source_analysis_parser_invalid", "analysis parser name must be 1 to 100 characters")
		}
		if ref.ParserVersion == "" || utf8.RuneCountInString(ref.ParserVersion) > maxParserVersion {
			return nil, customerrors.Invalid("source_analysis_parser_version_invalid", "analysis parser version must be 1 to 50 characters")
		}
		out = append(out, ref)
	}
	return out, nil
}

// MarkRunning moves a pending analysis to running.
func (a *Analysis) MarkRunning(at time.Time) error {
	if a.status != StatusPending {
		return customerrors.Conflict("source_analysis_state_conflict", "only a pending analysis can start running")
	}
	if at.Before(a.createdAt) {
		return customerrors.Invalid("source_analysis_time_invalid", "analysis start time is before its creation time")
	}
	a.status = StatusRunning
	a.startedAt = at
	a.touch(at)
	return nil
}

// Fail records a failure with its reason. A terminal analysis cannot fail.
func (a *Analysis) Fail(reason string, at time.Time) error {
	if a.status.IsTerminal() {
		return customerrors.Conflict("source_analysis_state_conflict", "a finished analysis cannot change")
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > maxFailureRunes {
		return customerrors.Invalid("source_analysis_failure_invalid", "analysis failure reason must be 1 to 2000 characters")
	}
	if at.Before(a.createdAt) {
		return customerrors.Invalid("source_analysis_time_invalid", "analysis finish time is before its creation time")
	}
	a.status = StatusFailed
	a.failureReason = reason
	a.finishedAt = at
	a.touch(at)
	return nil
}

// Succeed records the structured result. Every evidence item must reference a
// declared extraction. A succeeded analysis is immutable after this call.
func (a *Analysis) Succeed(findings []Finding, evidence []Evidence, provider, model string, at time.Time) error {
	if a.status != StatusRunning {
		return customerrors.Conflict("source_analysis_state_conflict", "only a running analysis can succeed")
	}
	provider = strings.TrimSpace(provider)
	model = strings.TrimSpace(model)
	if provider == "" || utf8.RuneCountInString(provider) > maxProviderRunes {
		return customerrors.Invalid("source_analysis_provider_invalid", "analysis provider must be 1 to 100 characters")
	}
	if model == "" || utf8.RuneCountInString(model) > maxModelRunes {
		return customerrors.Invalid("source_analysis_model_invalid", "analysis model must be 1 to 200 characters")
	}
	if at.Before(a.createdAt) {
		return customerrors.Invalid("source_analysis_time_invalid", "analysis finish time is before its creation time")
	}
	findingIDs := make(map[string]bool, len(findings))
	for _, f := range findings {
		if findingIDs[f.id] {
			return customerrors.Invalid("source_finding_id_duplicate", "a finding id can appear only once")
		}
		findingIDs[f.id] = true
	}
	declared := make(map[string]bool, len(a.extractions))
	for _, ref := range a.extractions {
		declared[ref.ExtractionID] = true
	}
	evidenceIDs := make(map[string]bool, len(evidence))
	for _, e := range evidence {
		if evidenceIDs[e.id] {
			return customerrors.Invalid("source_evidence_id_duplicate", "an evidence id can appear only once")
		}
		evidenceIDs[e.id] = true
		if !declared[e.extractionID] {
			return customerrors.Invalid("source_evidence_extraction_undeclared", "evidence points at an extraction the analysis did not declare")
		}
	}
	a.findings = append([]Finding(nil), findings...)
	a.evidence = append([]Evidence(nil), evidence...)
	a.provider = provider
	a.model = model
	a.status = StatusSucceeded
	a.finishedAt = at
	a.touch(at)
	return nil
}

// SetSuperseded marks a finished analysis as replaced by a newer one.
func (a *Analysis) SetSuperseded(at time.Time) error {
	if a.status != StatusSucceeded && a.status != StatusFailed {
		return customerrors.Conflict("source_analysis_state_conflict", "only a finished analysis can be superseded")
	}
	a.status = StatusSuperseded
	a.touch(at)
	return nil
}

func (a *Analysis) touch(at time.Time) {
	if at.After(a.updatedAt) {
		a.updatedAt = at
	}
}

// Accessors.
func (a *Analysis) ID() ID                   { return a.id }
func (a *Analysis) OwnerID() string          { return a.ownerID }
func (a *Analysis) Status() Status           { return a.status }
func (a *Analysis) IsTerminal() bool         { return a.status.IsTerminal() }
func (a *Analysis) InputFingerprint() string { return a.inputFingerprint }
func (a *Analysis) PromptID() string         { return a.promptID }
func (a *Analysis) PromptVersion() int       { return a.promptVersion }
func (a *Analysis) Provider() string         { return a.provider }
func (a *Analysis) Model() string            { return a.model }
func (a *Analysis) FailureReason() string    { return a.failureReason }
func (a *Analysis) Extractions() []ExtractionRef {
	return append([]ExtractionRef(nil), a.extractions...)
}
func (a *Analysis) Findings() []Finding   { return append([]Finding(nil), a.findings...) }
func (a *Analysis) Evidence() []Evidence  { return append([]Evidence(nil), a.evidence...) }
func (a *Analysis) StartedAt() time.Time  { return a.startedAt }
func (a *Analysis) FinishedAt() time.Time { return a.finishedAt }
func (a *Analysis) CreatedAt() time.Time  { return a.createdAt }
func (a *Analysis) UpdatedAt() time.Time  { return a.updatedAt }
