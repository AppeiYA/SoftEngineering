package http

import (
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/shared/response"
)

// PublicCourseDependencies holds the public catalog use cases the HTTP
// adapter calls. Each field is one inbound port.
type PublicCourseDependencies struct {
	List inbound.PublicCourseLister
	Get  inbound.PublicCourseGetter
}

// PublicCourseHandler translates public catalog requests into calls to the
// catalog use cases and maps the results to JSON. It holds no business logic
// and no draft data. These routes need no authentication.
type PublicCourseHandler struct {
	list inbound.PublicCourseLister
	get  inbound.PublicCourseGetter
}

// NewPublicCourseHandler builds the handler and refuses a missing use case,
// so the public routes are never registered half wired.
func NewPublicCourseHandler(deps PublicCourseDependencies) (*PublicCourseHandler, error) {
	switch {
	case deps.List == nil:
		return nil, fmt.Errorf("http: public course handler is missing the List use case")
	case deps.Get == nil:
		return nil, fmt.Errorf("http: public course handler is missing the Get use case")
	}
	return &PublicCourseHandler{list: deps.List, get: deps.Get}, nil
}

type publicChapterResponse struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Position int    `json:"position"`
}

type publicCourseDetailResponse struct {
	ID        string                  `json:"id"`
	Title     string                  `json:"title"`
	Summary   string                  `json:"summary"`
	Chapters  []publicChapterResponse `json:"chapters"`
	UpdatedAt time.Time               `json:"updated_at"`
}

type publicCourseListItemResponse struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Summary      string    `json:"summary"`
	ChapterCount int       `json:"chapter_count"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type publicCourseListResponse struct {
	Items    []publicCourseListItemResponse `json:"items"`
	Total    int                            `json:"total"`
	Page     int                            `json:"page"`
	PageSize int                            `json:"page_size"`
}

func newPublicCourseDetailResponse(view inbound.PublicCourseDetailView) publicCourseDetailResponse {
	chapters := make([]publicChapterResponse, 0, len(view.Chapters))
	for _, ch := range view.Chapters {
		chapters = append(chapters, publicChapterResponse{
			ID:       ch.ID,
			Title:    ch.Title,
			Position: ch.Position,
		})
	}

	return publicCourseDetailResponse{
		ID:        view.ID,
		Title:     view.Title,
		Summary:   view.Summary,
		Chapters:  chapters,
		UpdatedAt: view.UpdatedAt.UTC(),
	}
}

func newPublicCourseListResponse(list inbound.PublicCourseList) publicCourseListResponse {
	items := make([]publicCourseListItemResponse, 0, len(list.Items))
	for _, item := range list.Items {
		items = append(items, publicCourseListItemResponse{
			ID:           item.ID,
			Title:        item.Title,
			Summary:      item.Summary,
			ChapterCount: item.ChapterCount,
			UpdatedAt:    item.UpdatedAt.UTC(),
		})
	}

	return publicCourseListResponse{
		Items:    items,
		Total:    list.Total,
		Page:     list.Page,
		PageSize: list.PageSize,
	}
}

// List handles GET /public/courses.
func (h *PublicCourseHandler) List(c fiber.Ctx) error {
	page, err := queryInt(c, "page")
	if err != nil {
		return err
	}
	pageSize, err := queryInt(c, "pageSize")
	if err != nil {
		return err
	}

	list, err := h.list.List(c.Context(), inbound.ListPublicCoursesInput{
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		return err
	}

	return response.OK(c, newPublicCourseListResponse(list))
}

// Get handles GET /public/courses/:courseID.
func (h *PublicCourseHandler) Get(c fiber.Ctx) error {
	courseID, err := requirePathParam(c, "courseID", "course_id_invalid", "course id is required")
	if err != nil {
		return err
	}

	view, err := h.get.Get(c.Context(), inbound.GetPublicCourseInput{CourseID: courseID})
	if err != nil {
		return err
	}

	return response.OK(c, newPublicCourseDetailResponse(view))
}
