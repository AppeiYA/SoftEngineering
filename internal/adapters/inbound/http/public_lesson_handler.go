package http

import (
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/shared/response"
)

// PublicLessonHandler translates public lesson read requests into calls to
// the public lesson reader and maps the results to JSON. It holds no
// business logic and no draft data. These routes need no authentication.
type PublicLessonHandler struct {
	lessons inbound.LessonPublicReader
}

// NewPublicLessonHandler builds the handler and refuses a missing reader, so
// the public routes are never registered half wired.
func NewPublicLessonHandler(lessons inbound.LessonPublicReader) (*PublicLessonHandler, error) {
	if lessons == nil {
		return nil, fmt.Errorf("http: public lesson handler is missing the reader")
	}
	return &PublicLessonHandler{lessons: lessons}, nil
}

type publicLessonListItemResponse struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Position  int       `json:"position"`
	UpdatedAt time.Time `json:"updated_at"`
}

type publicLessonListResponse struct {
	Items    []publicLessonListItemResponse `json:"items"`
	Total    int                            `json:"total"`
	Page     int                            `json:"page"`
	PageSize int                            `json:"page_size"`
}

type publicLessonDetailResponse struct {
	ID               string                    `json:"id"`
	CourseID         string                    `json:"course_id"`
	ChapterID        string                    `json:"chapter_id"`
	Title            string                    `json:"title"`
	Introduction     string                    `json:"introduction"`
	PublishedVersion int                       `json:"published_version"`
	Objectives       []lessonObjectiveResponse `json:"objectives"`
	Sections         []lessonSectionResponse   `json:"sections"`
	UpdatedAt        time.Time                 `json:"updated_at"`
}

func newPublicLessonListResponse(list inbound.PublicLessonList) publicLessonListResponse {
	items := make([]publicLessonListItemResponse, 0, len(list.Items))
	for _, item := range list.Items {
		items = append(items, publicLessonListItemResponse{
			ID:        item.ID,
			Title:     item.Title,
			Position:  item.Position,
			UpdatedAt: item.UpdatedAt.UTC(),
		})
	}
	return publicLessonListResponse{Items: items, Total: list.Total, Page: list.Page, PageSize: list.PageSize}
}

func newPublicLessonDetailResponse(view inbound.PublicLessonDetailView) publicLessonDetailResponse {
	return publicLessonDetailResponse{
		ID:               view.ID,
		CourseID:         view.CourseID,
		ChapterID:        view.ChapterID,
		Title:            view.Title,
		Introduction:     view.Introduction,
		PublishedVersion: view.PublishedVersion,
		Objectives:       newLessonObjectiveResponses(view.Objectives),
		Sections:         newLessonSectionResponses(view.Sections),
		UpdatedAt:        view.UpdatedAt.UTC(),
	}
}

// ListPublishedByChapter handles
// GET /public/courses/:courseID/chapters/:chapterID/lessons.
func (h *PublicLessonHandler) ListPublishedByChapter(c fiber.Ctx) error {
	courseID, err := requirePathParam(c, "courseID", "course_id_invalid", "course id is required")
	if err != nil {
		return err
	}
	chapterID, err := requirePathParam(c, "chapterID", "chapter_id_invalid", "chapter id is required")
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

	list, err := h.lessons.ListPublishedByChapter(c.Context(), inbound.ListPublicLessonsByChapterInput{
		CourseID:  courseID,
		ChapterID: chapterID,
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		return err
	}
	return response.OK(c, newPublicLessonListResponse(list))
}

// GetPublished handles GET /public/lessons/:lessonID.
func (h *PublicLessonHandler) GetPublished(c fiber.Ctx) error {
	lessonID, err := lessonIDParam(c)
	if err != nil {
		return err
	}
	view, err := h.lessons.GetPublished(c.Context(), inbound.GetPublicLessonInput{LessonID: lessonID})
	if err != nil {
		return err
	}
	return response.OK(c, newPublicLessonDetailResponse(view))
}
