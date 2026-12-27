package http

import (
	"bytes"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/shared/response"
)

// AnalysisDependencies holds the source analysis use cases of the HTTP
// adapter.
type AnalysisDependencies struct {
	Start   inbound.SourceAnalysisStarter
	Get     inbound.SourceAnalysisGetter
	List    inbound.SourceAnalysisLister
	Process inbound.SourceAnalysisProcessor
}

// AnalysisHandler translates HTTP requests for source analyses into calls to
// the analysis use cases. It holds no business logic.
type AnalysisHandler struct {
	start   inbound.SourceAnalysisStarter
	get     inbound.SourceAnalysisGetter
	list    inbound.SourceAnalysisLister
	process inbound.SourceAnalysisProcessor
}

// NewAnalysisHandler builds the handler and refuses a missing use case.
func NewAnalysisHandler(deps AnalysisDependencies) (*AnalysisHandler, error) {
	missing := ""
	switch {
	case deps.Start == nil:
		missing = "Start"
	case deps.Get == nil:
		missing = "Get"
	case deps.List == nil:
		missing = "List"
	case deps.Process == nil:
		missing = "Process"
	}
	if missing != "" {
		return nil, fmt.Errorf("http: analysis handler is missing the %s use case", missing)
	}
	return &AnalysisHandler{start: deps.Start, get: deps.Get, list: deps.List, process: deps.Process}, nil
}

type startAnalysisRequest struct {
	ExtractionIDs []string `json:"extractionIds"`
}

type analysisExtractionRefResponse struct {
	ExtractionID  string `json:"extractionId"`
	SourceID      string `json:"sourceId"`
	AssetChecksum string `json:"assetChecksum"`
	ParserName    string `json:"parserName"`
	ParserVersion string `json:"parserVersion"`
}

type analysisFindingResponse struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

type analysisEvidenceResponse struct {
	ID             string `json:"id"`
	ExtractionID   string `json:"extractionId"`
	SegmentID      string `json:"segmentId"`
	Claim          string `json:"claim"`
	TextHash       string `json:"textHash"`
	Preview        string `json:"preview"`
	PageStart      int    `json:"pageStart,omitempty"`
	PageEnd        int    `json:"pageEnd,omitempty"`
	SlideStart     int    `json:"slideStart,omitempty"`
	SlideEnd       int    `json:"slideEnd,omitempty"`
	ParagraphStart int    `json:"paragraphStart,omitempty"`
	ParagraphEnd   int    `json:"paragraphEnd,omitempty"`
	CharStart      int    `json:"charStart,omitempty"`
	CharEnd        int    `json:"charEnd,omitempty"`
}

type analysisResponse struct {
	ID               string                          `json:"id"`
	OwnerID          string                          `json:"ownerId"`
	Status           string                          `json:"status"`
	InputFingerprint string                          `json:"inputFingerprint"`
	PromptID         string                          `json:"promptId"`
	PromptVersion    int                             `json:"promptVersion"`
	Provider         string                          `json:"provider,omitempty"`
	Model            string                          `json:"model,omitempty"`
	FailureReason    string                          `json:"failureReason,omitempty"`
	Extractions      []analysisExtractionRefResponse `json:"extractions"`
	Findings         []analysisFindingResponse       `json:"findings"`
	Evidence         []analysisEvidenceResponse      `json:"evidence"`
	StartedAt        time.Time                       `json:"startedAt,omitempty"`
	FinishedAt       time.Time                       `json:"finishedAt,omitempty"`
	CreatedAt        time.Time                       `json:"createdAt"`
	UpdatedAt        time.Time                       `json:"updatedAt"`
}

type analysisListItemResponse struct {
	ID            string    `json:"id"`
	OwnerID       string    `json:"ownerId"`
	Status        string    `json:"status"`
	PromptID      string    `json:"promptId"`
	PromptVersion int       `json:"promptVersion"`
	Provider      string    `json:"provider,omitempty"`
	Model         string    `json:"model,omitempty"`
	FindingCount  int       `json:"findingCount"`
	EvidenceCount int       `json:"evidenceCount"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type analysisListResponse struct {
	Items    []analysisListItemResponse `json:"items"`
	Total    int                        `json:"total"`
	Page     int                        `json:"page"`
	PageSize int                        `json:"pageSize"`
}

func newAnalysisResponse(view inbound.SourceAnalysisView) analysisResponse {
	refs := make([]analysisExtractionRefResponse, 0, len(view.Extractions))
	for _, ref := range view.Extractions {
		refs = append(refs, analysisExtractionRefResponse{
			ExtractionID:  ref.ExtractionID,
			SourceID:      ref.SourceID,
			AssetChecksum: ref.AssetChecksum,
			ParserName:    ref.ParserName,
			ParserVersion: ref.ParserVersion,
		})
	}
	findings := make([]analysisFindingResponse, 0, len(view.Findings))
	for _, finding := range view.Findings {
		findings = append(findings, analysisFindingResponse{
			ID:     finding.ID,
			Kind:   finding.Kind,
			Title:  finding.Title,
			Detail: finding.Detail,
		})
	}
	evidence := make([]analysisEvidenceResponse, 0, len(view.Evidence))
	for _, item := range view.Evidence {
		evidence = append(evidence, analysisEvidenceResponse{
			ID:             item.ID,
			ExtractionID:   item.ExtractionID,
			SegmentID:      item.SegmentID,
			Claim:          item.Claim,
			TextHash:       item.TextHash,
			Preview:        item.Preview,
			PageStart:      item.PageStart,
			PageEnd:        item.PageEnd,
			SlideStart:     item.SlideStart,
			SlideEnd:       item.SlideEnd,
			ParagraphStart: item.ParagraphStart,
			ParagraphEnd:   item.ParagraphEnd,
			CharStart:      item.CharStart,
			CharEnd:        item.CharEnd,
		})
	}
	return analysisResponse{
		ID:               view.ID,
		OwnerID:          view.OwnerID,
		Status:           view.Status,
		InputFingerprint: view.InputFingerprint,
		PromptID:         view.PromptID,
		PromptVersion:    view.PromptVersion,
		Provider:         view.Provider,
		Model:            view.Model,
		FailureReason:    view.FailureReason,
		Extractions:      refs,
		Findings:         findings,
		Evidence:         evidence,
		StartedAt:        view.StartedAt.UTC(),
		FinishedAt:       view.FinishedAt.UTC(),
		CreatedAt:        view.CreatedAt.UTC(),
		UpdatedAt:        view.UpdatedAt.UTC(),
	}
}

func newAnalysisListResponse(list inbound.SourceAnalysisList) analysisListResponse {
	items := make([]analysisListItemResponse, 0, len(list.Items))
	for _, item := range list.Items {
		items = append(items, analysisListItemResponse{
			ID:            item.ID,
			OwnerID:       item.OwnerID,
			Status:        item.Status,
			PromptID:      item.PromptID,
			PromptVersion: item.PromptVersion,
			Provider:      item.Provider,
			Model:         item.Model,
			FindingCount:  item.FindingCount,
			EvidenceCount: item.EvidenceCount,
			CreatedAt:     item.CreatedAt.UTC(),
			UpdatedAt:     item.UpdatedAt.UTC(),
		})
	}
	return analysisListResponse{Items: items, Total: list.Total, Page: list.Page, PageSize: list.PageSize}
}

// Start handles POST /me/extractions/:extractionID/analyses. The body may add
// more extraction ids; the path extraction is always analysed.
func (h *AnalysisHandler) Start(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	extractionID, err := requirePathParam(c, "extractionID", "extraction_id_invalid", "extraction id is required")
	if err != nil {
		return err
	}
	ids := []string{extractionID}
	if len(bytes.TrimSpace(c.Body())) > 0 {
		var req startAnalysisRequest
		if err := decodeJSON(c, &req); err != nil {
			return err
		}
		ids = append(ids, req.ExtractionIDs...)
	}

	view, err := h.start.Start(c.Context(), inbound.StartSourceAnalysisInput{Actor: actor, ExtractionIDs: ids})
	if err != nil {
		return err
	}
	return response.Created(c, newAnalysisResponse(view))
}

// List handles GET /me/extractions/:extractionID/analyses.
func (h *AnalysisHandler) List(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	extractionID, err := requirePathParam(c, "extractionID", "extraction_id_invalid", "extraction id is required")
	if err != nil {
		return err
	}
	page, err := queryInt(c, "page")
	if err != nil {
		return err
	}
	pageSize, err := queryInt(c, "pageSize")
	if err != nil {
		return err
	}

	list, err := h.list.List(c.Context(), inbound.ListSourceAnalysesInput{
		Actor:        actor,
		ExtractionID: extractionID,
		Page:         page,
		PageSize:     pageSize,
	})
	if err != nil {
		return err
	}
	return response.OK(c, newAnalysisListResponse(list))
}

// Get handles GET /me/analyses/:analysisID.
func (h *AnalysisHandler) Get(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	analysisID, err := requirePathParam(c, "analysisID", "analysis_id_invalid", "analysis id is required")
	if err != nil {
		return err
	}
	view, err := h.get.Get(c.Context(), inbound.GetSourceAnalysisInput{Actor: actor, AnalysisID: analysisID})
	if err != nil {
		return err
	}
	return response.OK(c, newAnalysisResponse(view))
}

// Process handles POST /me/analyses/:analysisID/process. The worker calls the
// same use case; this route runs one attempt on demand.
func (h *AnalysisHandler) Process(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	analysisID, err := requirePathParam(c, "analysisID", "analysis_id_invalid", "analysis id is required")
	if err != nil {
		return err
	}
	view, err := h.process.Process(c.Context(), inbound.ProcessSourceAnalysisInput{Actor: actor, AnalysisID: analysisID})
	if err != nil {
		return err
	}
	return response.OK(c, newAnalysisResponse(view))
}
