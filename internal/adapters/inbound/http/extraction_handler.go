package http

import (
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/shared/response"
)

// ExtractionDependencies holds the extraction use cases of the HTTP adapter.
type ExtractionDependencies struct {
	Start   inbound.SourceExtractionStarter
	Get     inbound.SourceExtractionGetter
	List    inbound.SourceExtractionLister
	Process inbound.SourceExtractionProcessor
}

// ExtractionHandler translates HTTP requests for extraction attempts into
// calls to the extraction use cases. It holds no business logic.
type ExtractionHandler struct {
	start   inbound.SourceExtractionStarter
	get     inbound.SourceExtractionGetter
	list    inbound.SourceExtractionLister
	process inbound.SourceExtractionProcessor
}

// NewExtractionHandler builds the handler and refuses a missing use case.
func NewExtractionHandler(deps ExtractionDependencies) (*ExtractionHandler, error) {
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
		return nil, fmt.Errorf("http: extraction handler is missing the %s use case", missing)
	}

	return &ExtractionHandler{
		start:   deps.Start,
		get:     deps.Get,
		list:    deps.List,
		process: deps.Process,
	}, nil
}

type startExtractionRequest struct {
	AssetID string `json:"assetId"`
}

type extractionSegmentResponse struct {
	ID             string `json:"id"`
	ParentID       string `json:"parentId,omitempty"`
	Kind           string `json:"kind"`
	Label          string `json:"label,omitempty"`
	PageStart      int    `json:"pageStart,omitempty"`
	PageEnd        int    `json:"pageEnd,omitempty"`
	SlideStart     int    `json:"slideStart,omitempty"`
	SlideEnd       int    `json:"slideEnd,omitempty"`
	ChapterLabel   string `json:"chapterLabel,omitempty"`
	SectionLabel   string `json:"sectionLabel,omitempty"`
	ParagraphStart int    `json:"paragraphStart,omitempty"`
	ParagraphEnd   int    `json:"paragraphEnd,omitempty"`
	CharStart      int    `json:"charStart,omitempty"`
	CharEnd        int    `json:"charEnd,omitempty"`
	Order          int    `json:"order"`
	TextHash       string `json:"textHash"`
	Preview        string `json:"preview"`
}

type extractionResponse struct {
	ID            string                      `json:"id"`
	SourceID      string                      `json:"sourceId"`
	AssetID       string                      `json:"assetId"`
	AssetChecksum string                      `json:"assetChecksum"`
	Number        int                         `json:"number"`
	Status        string                      `json:"status"`
	ParserName    string                      `json:"parserName"`
	ParserVersion string                      `json:"parserVersion"`
	ArtifactRef   string                      `json:"artifactRef"`
	FailureReason string                      `json:"failureReason,omitempty"`
	SegmentCount  int                         `json:"segmentCount"`
	Segments      []extractionSegmentResponse `json:"segments"`
	StartedAt     time.Time                   `json:"startedAt,omitempty"`
	FinishedAt    time.Time                   `json:"finishedAt,omitempty"`
	CreatedAt     time.Time                   `json:"createdAt"`
	UpdatedAt     time.Time                   `json:"updatedAt"`
}

type extractionListItemResponse struct {
	ID            string    `json:"id"`
	SourceID      string    `json:"sourceId"`
	AssetID       string    `json:"assetId"`
	AssetChecksum string    `json:"assetChecksum"`
	Number        int       `json:"number"`
	Status        string    `json:"status"`
	ParserName    string    `json:"parserName"`
	ParserVersion string    `json:"parserVersion"`
	SegmentCount  int       `json:"segmentCount"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type extractionListResponse struct {
	Items    []extractionListItemResponse `json:"items"`
	Total    int                          `json:"total"`
	Page     int                          `json:"page"`
	PageSize int                          `json:"pageSize"`
}

func newExtractionResponse(view inbound.SourceExtractionView) extractionResponse {
	segments := make([]extractionSegmentResponse, 0, len(view.Segments))
	for _, s := range view.Segments {
		segments = append(segments, extractionSegmentResponse{
			ID:             s.ID,
			ParentID:       s.ParentID,
			Kind:           s.Kind,
			Label:          s.Label,
			PageStart:      s.PageStart,
			PageEnd:        s.PageEnd,
			SlideStart:     s.SlideStart,
			SlideEnd:       s.SlideEnd,
			ChapterLabel:   s.ChapterLabel,
			SectionLabel:   s.SectionLabel,
			ParagraphStart: s.ParagraphStart,
			ParagraphEnd:   s.ParagraphEnd,
			CharStart:      s.CharStart,
			CharEnd:        s.CharEnd,
			Order:          s.Order,
			TextHash:       s.TextHash,
			Preview:        s.Preview,
		})
	}
	return extractionResponse{
		ID:            view.ID,
		SourceID:      view.SourceID,
		AssetID:       view.AssetID,
		AssetChecksum: view.AssetChecksum,
		Number:        view.Number,
		Status:        view.Status,
		ParserName:    view.ParserName,
		ParserVersion: view.ParserVersion,
		ArtifactRef:   view.ArtifactRef,
		FailureReason: view.FailureReason,
		SegmentCount:  view.SegmentCount,
		Segments:      segments,
		StartedAt:     view.StartedAt.UTC(),
		FinishedAt:    view.FinishedAt.UTC(),
		CreatedAt:     view.CreatedAt.UTC(),
		UpdatedAt:     view.UpdatedAt.UTC(),
	}
}

func newExtractionListResponse(list inbound.SourceExtractionList) extractionListResponse {
	items := make([]extractionListItemResponse, 0, len(list.Items))
	for _, item := range list.Items {
		items = append(items, extractionListItemResponse{
			ID:            item.ID,
			SourceID:      item.SourceID,
			AssetID:       item.AssetID,
			AssetChecksum: item.AssetChecksum,
			Number:        item.Number,
			Status:        item.Status,
			ParserName:    item.ParserName,
			ParserVersion: item.ParserVersion,
			SegmentCount:  item.SegmentCount,
			CreatedAt:     item.CreatedAt.UTC(),
			UpdatedAt:     item.UpdatedAt.UTC(),
		})
	}
	return extractionListResponse{
		Items:    items,
		Total:    list.Total,
		Page:     list.Page,
		PageSize: list.PageSize,
	}
}

// Start handles POST /me/sources/:sourceID/extractions. It records a pending
// attempt and enqueues the job; the worker parses the file.
func (h *ExtractionHandler) Start(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	sourceID, err := requirePathParam(c, "sourceID", "source_id_invalid", "source id is required")
	if err != nil {
		return err
	}
	var req startExtractionRequest
	if err := decodeJSON(c, &req); err != nil {
		return err
	}

	view, err := h.start.Start(c.Context(), inbound.StartSourceExtractionInput{
		Actor:    actor,
		SourceID: sourceID,
		AssetID:  req.AssetID,
	})
	if err != nil {
		return err
	}
	return response.Created(c, newExtractionResponse(view))
}

// List handles GET /me/sources/:sourceID/extractions.
func (h *ExtractionHandler) List(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	sourceID, err := requirePathParam(c, "sourceID", "source_id_invalid", "source id is required")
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

	list, err := h.list.List(c.Context(), inbound.ListSourceExtractionsInput{
		Actor:    actor,
		SourceID: sourceID,
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		return err
	}
	return response.OK(c, newExtractionListResponse(list))
}

// Get handles GET /me/extractions/:extractionID.
func (h *ExtractionHandler) Get(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	extractionID, err := requirePathParam(c, "extractionID", "extraction_id_invalid", "extraction id is required")
	if err != nil {
		return err
	}

	view, err := h.get.Get(c.Context(), inbound.GetSourceExtractionInput{Actor: actor, ExtractionID: extractionID})
	if err != nil {
		return err
	}
	return response.OK(c, newExtractionResponse(view))
}

// Process handles POST /me/extractions/:extractionID/process. The worker calls
// the same use case; this route runs one attempt on demand.
func (h *ExtractionHandler) Process(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	extractionID, err := requirePathParam(c, "extractionID", "extraction_id_invalid", "extraction id is required")
	if err != nil {
		return err
	}

	view, err := h.process.Process(c.Context(), inbound.ProcessSourceExtractionInput{Actor: actor, ExtractionID: extractionID})
	if err != nil {
		return err
	}
	return response.OK(c, newExtractionResponse(view))
}
