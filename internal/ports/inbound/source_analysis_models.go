package inbound

import "time"

// StartSourceAnalysisInput starts one analysis over one or more exact
// extractions. Only the owner of every analysed source may start it.
type StartSourceAnalysisInput struct {
	Actor         Identity
	ExtractionIDs []string
}

// GetSourceAnalysisInput asks for one analysis.
type GetSourceAnalysisInput struct {
	Actor      Identity
	AnalysisID string
}

// ListSourceAnalysesInput asks for one page of analyses of one extraction.
type ListSourceAnalysesInput struct {
	Actor        Identity
	ExtractionID string
	Page         int
	PageSize     int
}

// ProcessSourceAnalysisInput is the command for one analysis attempt. An
// empty Actor skips the owner check only for a trusted background job.
type ProcessSourceAnalysisInput struct {
	Actor      Identity
	AnalysisID string
}

// SourceExtractionRefView is one extraction an analysis declares.
type SourceExtractionRefView struct {
	ExtractionID  string
	SourceID      string
	AssetChecksum string
	ParserName    string
	ParserVersion string
}

// SourceFindingView is one structured finding.
type SourceFindingView struct {
	ID     string
	Kind   string
	Title  string
	Detail string
}

// SourceEvidenceView is one claim with its exact segment reference.
type SourceEvidenceView struct {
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

// SourceAnalysisView is one analysis with its refs, findings and evidence.
type SourceAnalysisView struct {
	ID               string
	OwnerID          string
	Status           string
	InputFingerprint string
	PromptID         string
	PromptVersion    int
	Provider         string
	Model            string
	FailureReason    string
	Extractions      []SourceExtractionRefView
	Findings         []SourceFindingView
	Evidence         []SourceEvidenceView
	StartedAt        time.Time
	FinishedAt       time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// SourceAnalysisListItem is one row of an analysis list.
type SourceAnalysisListItem struct {
	ID            string
	OwnerID       string
	Status        string
	PromptID      string
	PromptVersion int
	Provider      string
	Model         string
	FindingCount  int
	EvidenceCount int
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// SourceAnalysisList is one page of analyses.
type SourceAnalysisList struct {
	Items    []SourceAnalysisListItem
	Total    int
	Page     int
	PageSize int
}
