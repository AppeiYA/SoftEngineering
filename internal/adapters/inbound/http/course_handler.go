package http

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
	"github.com/seplatform/backend/internal/shared/response"
)

const ifMatchHeader = "If-Match"

// courseETagPrefix is the stable part of the course ETag. A course at
// version 3 has the ETag "course-3".
const courseETagPrefix = "course-"

// CourseDependencies holds the course use cases the HTTP adapter calls. Each
// field is one inbound port, so a handler depends only on the operation it
// needs.
type CourseDependencies struct {
	Create           inbound.CourseCreator
	List             inbound.CourseLister
	Get              inbound.CourseGetter
	UpdateDetails    inbound.CourseDetailsUpdater
	AddChapter       inbound.ChapterAdder
	RenameChapter    inbound.ChapterRenamer
	MoveChapter      inbound.ChapterMover
	RemoveChapter    inbound.ChapterRemover
	PublishChapter   inbound.ChapterPublisher
	UnpublishChapter inbound.ChapterUnpublisher
	PublishCourse    inbound.CoursePublisher
	UnpublishCourse  inbound.CourseUnpublisher
}

// CourseHandler translates HTTP requests for the 12 course operations into
// calls to the course use cases and maps the results back to JSON. It holds
// no business logic.
type CourseHandler struct {
	create           inbound.CourseCreator
	list             inbound.CourseLister
	get              inbound.CourseGetter
	updateDetails    inbound.CourseDetailsUpdater
	addChapter       inbound.ChapterAdder
	renameChapter    inbound.ChapterRenamer
	moveChapter      inbound.ChapterMover
	removeChapter    inbound.ChapterRemover
	publishChapter   inbound.ChapterPublisher
	unpublishChapter inbound.ChapterUnpublisher
	publishCourse    inbound.CoursePublisher
	unpublishCourse  inbound.CourseUnpublisher
}

// NewCourseHandler builds the handler and refuses a missing use case, so a
// route group is never registered half wired.
func NewCourseHandler(deps CourseDependencies) (*CourseHandler, error) {
	missing := ""
	switch {
	case deps.Create == nil:
		missing = "Create"
	case deps.List == nil:
		missing = "List"
	case deps.Get == nil:
		missing = "Get"
	case deps.UpdateDetails == nil:
		missing = "UpdateDetails"
	case deps.AddChapter == nil:
		missing = "AddChapter"
	case deps.RenameChapter == nil:
		missing = "RenameChapter"
	case deps.MoveChapter == nil:
		missing = "MoveChapter"
	case deps.RemoveChapter == nil:
		missing = "RemoveChapter"
	case deps.PublishChapter == nil:
		missing = "PublishChapter"
	case deps.UnpublishChapter == nil:
		missing = "UnpublishChapter"
	case deps.PublishCourse == nil:
		missing = "PublishCourse"
	case deps.UnpublishCourse == nil:
		missing = "UnpublishCourse"
	}
	if missing != "" {
		return nil, fmt.Errorf("http: course handler is missing the %s use case", missing)
	}

	return &CourseHandler{
		create:           deps.Create,
		list:             deps.List,
		get:              deps.Get,
		updateDetails:    deps.UpdateDetails,
		addChapter:       deps.AddChapter,
		renameChapter:    deps.RenameChapter,
		moveChapter:      deps.MoveChapter,
		removeChapter:    deps.RemoveChapter,
		publishChapter:   deps.PublishChapter,
		unpublishChapter: deps.UnpublishChapter,
		publishCourse:    deps.PublishCourse,
		unpublishCourse:  deps.UnpublishCourse,
	}, nil
}

// Request and response types stay inside the HTTP adapter. They carry the
// JSON tags; the inbound port models do not.

type createCourseRequest struct {
	Title   string `json:"title"`
	Summary string `json:"summary"`
}

type updateCourseRequest struct {
	Title           *string `json:"title"`
	Summary         *string `json:"summary"`
	ExpectedVersion *int64  `json:"expectedVersion"`
}

type addChapterRequest struct {
	Title           string `json:"title"`
	ExpectedVersion *int64 `json:"expectedVersion"`
}

type renameChapterRequest struct {
	Title           string `json:"title"`
	ExpectedVersion *int64 `json:"expectedVersion"`
}

type moveChapterRequest struct {
	Position        int    `json:"position"`
	ExpectedVersion *int64 `json:"expectedVersion"`
}

type chapterResponse struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Position  int       `json:"position"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type courseDetailResponse struct {
	ID        string            `json:"id"`
	Title     string            `json:"title"`
	Summary   string            `json:"summary"`
	Status    string            `json:"status"`
	Version   int64             `json:"version"`
	Chapters  []chapterResponse `json:"chapters"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

type courseListItemResponse struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Summary      string    `json:"summary"`
	Status       string    `json:"status"`
	Version      int64     `json:"version"`
	ChapterCount int       `json:"chapter_count"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type courseListResponse struct {
	Items    []courseListItemResponse `json:"items"`
	Total    int                      `json:"total"`
	Page     int                      `json:"page"`
	PageSize int                      `json:"page_size"`
}

func newCourseDetailResponse(view inbound.CourseDetailView) courseDetailResponse {
	chapters := make([]chapterResponse, 0, len(view.Chapters))
	for _, ch := range view.Chapters {
		chapters = append(chapters, chapterResponse{
			ID:        ch.ID,
			Title:     ch.Title,
			Position:  ch.Position,
			Status:    ch.Status,
			CreatedAt: ch.CreatedAt.UTC(),
			UpdatedAt: ch.UpdatedAt.UTC(),
		})
	}

	return courseDetailResponse{
		ID:        view.ID,
		Title:     view.Title,
		Summary:   view.Summary,
		Status:    view.Status,
		Version:   view.Version,
		Chapters:  chapters,
		CreatedAt: view.CreatedAt.UTC(),
		UpdatedAt: view.UpdatedAt.UTC(),
	}
}

func newCourseListResponse(list inbound.CourseList) courseListResponse {
	items := make([]courseListItemResponse, 0, len(list.Items))
	for _, item := range list.Items {
		items = append(items, courseListItemResponse{
			ID:           item.ID,
			Title:        item.Title,
			Summary:      item.Summary,
			Status:       item.Status,
			Version:      item.Version,
			ChapterCount: item.ChapterCount,
			CreatedAt:    item.CreatedAt.UTC(),
			UpdatedAt:    item.UpdatedAt.UTC(),
		})
	}

	return courseListResponse{
		Items:    items,
		Total:    list.Total,
		Page:     list.Page,
		PageSize: list.PageSize,
	}
}

// decodeJSON reads one strict JSON object from the request body. Unknown
// fields and trailing data are refused, so a client typo does not pass
// silently.
func decodeJSON(c fiber.Ctx, dst any) error {
	body := bytes.TrimSpace(c.Body())
	if len(body) == 0 {
		return customerrors.Invalid("invalid_body", "request body is required")
	}

	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return customerrors.Invalid("invalid_body", "request body is not valid JSON for this route")
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return customerrors.Invalid("invalid_body", "request body must contain one JSON object")
	}
	return nil
}

func courseETag(version int64) string {
	return `"` + courseETagPrefix + strconv.FormatInt(version, 10) + `"`
}

func parseIfMatch(raw string) (int64, error) {
	value := strings.TrimSpace(raw)
	if len(value) < 2 || value[0] != '"' || value[len(value)-1] != '"' {
		return 0, customerrors.Invalid("version_invalid", `If-Match must be a quoted course ETag such as "course-3"`)
	}
	inner := value[1 : len(value)-1]
	if !strings.HasPrefix(inner, courseETagPrefix) {
		return 0, customerrors.Invalid("version_invalid", `If-Match must be a course ETag such as "course-3"`)
	}
	version, err := strconv.ParseInt(strings.TrimPrefix(inner, courseETagPrefix), 10, 64)
	if err != nil || version < 1 {
		return 0, customerrors.Invalid("version_invalid", `If-Match must hold a positive course version such as "course-3"`)
	}
	return version, nil
}

// expectedVersion reads the expected aggregate version from If-Match or the
// body expectedVersion field. Both may be sent only when they agree. A
// missing version is a validation error.
func expectedVersion(c fiber.Ctx, bodyValue *int64) (int64, error) {
	rawHeader := strings.TrimSpace(c.Get(ifMatchHeader))
	var headerVersion int64
	hasHeader := rawHeader != ""
	if hasHeader {
		version, err := parseIfMatch(rawHeader)
		if err != nil {
			return 0, err
		}
		headerVersion = version
	}

	var bodyVersion int64
	hasBody := bodyValue != nil
	if hasBody {
		if *bodyValue < 1 {
			return 0, customerrors.Invalid("version_invalid", "expectedVersion must be a positive integer")
		}
		bodyVersion = *bodyValue
	}

	switch {
	case hasHeader && hasBody:
		if headerVersion != bodyVersion {
			return 0, customerrors.Invalid("version_mismatch", "If-Match and expectedVersion must give the same version")
		}
		return headerVersion, nil
	case hasHeader:
		return headerVersion, nil
	case hasBody:
		return bodyVersion, nil
	default:
		return 0, customerrors.Invalid("version_required", "send If-Match or expectedVersion")
	}
}

func requirePathParam(c fiber.Ctx, name, code, message string) (string, error) {
	value := strings.TrimSpace(c.Params(name))
	if value == "" {
		return "", customerrors.Invalid(code, message)
	}
	return value, nil
}

func (h *CourseHandler) courseID(c fiber.Ctx) (string, error) {
	return requirePathParam(c, "courseID", "course_id_invalid", "course id is required")
}

func (h *CourseHandler) chapterID(c fiber.Ctx) (string, error) {
	return requirePathParam(c, "chapterID", "chapter_id_invalid", "chapter id is required")
}

// Create handles POST /courses.
func (h *CourseHandler) Create(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	var req createCourseRequest
	if err := decodeJSON(c, &req); err != nil {
		return err
	}

	view, err := h.create.Create(c.Context(), inbound.CreateCourseInput{
		Actor:   actor,
		Title:   req.Title,
		Summary: req.Summary,
	})
	if err != nil {
		return err
	}

	c.Set("ETag", courseETag(view.Version))
	return response.Created(c, newCourseDetailResponse(view))
}

// List handles GET /courses.
func (h *CourseHandler) List(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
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

	list, err := h.list.List(c.Context(), inbound.ListCoursesInput{
		Actor:    actor,
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		return err
	}

	return response.OK(c, newCourseListResponse(list))
}

func queryInt(c fiber.Ctx, name string) (int, error) {
	raw := strings.TrimSpace(c.Query(name))
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, customerrors.Invalid("invalid_query", name+" must be an integer")
	}
	return value, nil
}

// Get handles GET /courses/:courseID.
func (h *CourseHandler) Get(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	courseID, err := h.courseID(c)
	if err != nil {
		return err
	}

	view, err := h.get.Get(c.Context(), inbound.GetCourseInput{Actor: actor, CourseID: courseID})
	if err != nil {
		return err
	}

	c.Set("ETag", courseETag(view.Version))
	return response.OK(c, newCourseDetailResponse(view))
}

// UpdateDetails handles PATCH /courses/:courseID.
func (h *CourseHandler) UpdateDetails(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	courseID, err := h.courseID(c)
	if err != nil {
		return err
	}

	var req updateCourseRequest
	if err := decodeJSON(c, &req); err != nil {
		return err
	}
	expected, err := expectedVersion(c, req.ExpectedVersion)
	if err != nil {
		return err
	}

	view, err := h.updateDetails.UpdateDetails(c.Context(), inbound.UpdateCourseDetailsInput{
		Actor:           actor,
		CourseID:        courseID,
		Title:           req.Title,
		Summary:         req.Summary,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}

	c.Set("ETag", courseETag(view.Version))
	return response.OK(c, newCourseDetailResponse(view))
}

// AddChapter handles POST /courses/:courseID/chapters.
func (h *CourseHandler) AddChapter(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	courseID, err := h.courseID(c)
	if err != nil {
		return err
	}

	var req addChapterRequest
	if err := decodeJSON(c, &req); err != nil {
		return err
	}
	expected, err := expectedVersion(c, req.ExpectedVersion)
	if err != nil {
		return err
	}

	view, err := h.addChapter.AddChapter(c.Context(), inbound.AddChapterInput{
		Actor:           actor,
		CourseID:        courseID,
		Title:           req.Title,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}

	c.Set("ETag", courseETag(view.Version))
	return response.Created(c, newCourseDetailResponse(view))
}

// RenameChapter handles PATCH /courses/:courseID/chapters/:chapterID.
func (h *CourseHandler) RenameChapter(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	courseID, err := h.courseID(c)
	if err != nil {
		return err
	}
	chapterID, err := h.chapterID(c)
	if err != nil {
		return err
	}

	var req renameChapterRequest
	if err := decodeJSON(c, &req); err != nil {
		return err
	}
	expected, err := expectedVersion(c, req.ExpectedVersion)
	if err != nil {
		return err
	}

	view, err := h.renameChapter.RenameChapter(c.Context(), inbound.RenameChapterInput{
		Actor:           actor,
		CourseID:        courseID,
		ChapterID:       chapterID,
		Title:           req.Title,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}

	c.Set("ETag", courseETag(view.Version))
	return response.OK(c, newCourseDetailResponse(view))
}

// MoveChapter handles POST /courses/:courseID/chapters/:chapterID/move.
func (h *CourseHandler) MoveChapter(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	courseID, err := h.courseID(c)
	if err != nil {
		return err
	}
	chapterID, err := h.chapterID(c)
	if err != nil {
		return err
	}

	var req moveChapterRequest
	if err := decodeJSON(c, &req); err != nil {
		return err
	}
	expected, err := expectedVersion(c, req.ExpectedVersion)
	if err != nil {
		return err
	}

	view, err := h.moveChapter.MoveChapter(c.Context(), inbound.MoveChapterInput{
		Actor:           actor,
		CourseID:        courseID,
		ChapterID:       chapterID,
		Position:        req.Position,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}

	c.Set("ETag", courseETag(view.Version))
	return response.OK(c, newCourseDetailResponse(view))
}

// RemoveChapter handles DELETE /courses/:courseID/chapters/:chapterID.
func (h *CourseHandler) RemoveChapter(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	courseID, err := h.courseID(c)
	if err != nil {
		return err
	}
	chapterID, err := h.chapterID(c)
	if err != nil {
		return err
	}
	expected, err := expectedVersion(c, nil)
	if err != nil {
		return err
	}

	view, err := h.removeChapter.RemoveChapter(c.Context(), inbound.RemoveChapterInput{
		Actor:           actor,
		CourseID:        courseID,
		ChapterID:       chapterID,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}

	c.Set("ETag", courseETag(view.Version))
	return response.OK(c, newCourseDetailResponse(view))
}

// PublishChapter handles POST /courses/:courseID/chapters/:chapterID/publish.
func (h *CourseHandler) PublishChapter(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	courseID, err := h.courseID(c)
	if err != nil {
		return err
	}
	chapterID, err := h.chapterID(c)
	if err != nil {
		return err
	}
	expected, err := expectedVersion(c, nil)
	if err != nil {
		return err
	}

	view, err := h.publishChapter.PublishChapter(c.Context(), inbound.PublishChapterInput{
		Actor:           actor,
		CourseID:        courseID,
		ChapterID:       chapterID,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}

	c.Set("ETag", courseETag(view.Version))
	return response.OK(c, newCourseDetailResponse(view))
}

// UnpublishChapter handles POST /courses/:courseID/chapters/:chapterID/unpublish.
func (h *CourseHandler) UnpublishChapter(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	courseID, err := h.courseID(c)
	if err != nil {
		return err
	}
	chapterID, err := h.chapterID(c)
	if err != nil {
		return err
	}
	expected, err := expectedVersion(c, nil)
	if err != nil {
		return err
	}

	view, err := h.unpublishChapter.UnpublishChapter(c.Context(), inbound.UnpublishChapterInput{
		Actor:           actor,
		CourseID:        courseID,
		ChapterID:       chapterID,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}

	c.Set("ETag", courseETag(view.Version))
	return response.OK(c, newCourseDetailResponse(view))
}

// PublishCourse handles POST /courses/:courseID/publish.
func (h *CourseHandler) PublishCourse(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	courseID, err := h.courseID(c)
	if err != nil {
		return err
	}
	expected, err := expectedVersion(c, nil)
	if err != nil {
		return err
	}

	view, err := h.publishCourse.Publish(c.Context(), inbound.PublishCourseInput{
		Actor:           actor,
		CourseID:        courseID,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}

	c.Set("ETag", courseETag(view.Version))
	return response.OK(c, newCourseDetailResponse(view))
}

// UnpublishCourse handles POST /courses/:courseID/unpublish.
func (h *CourseHandler) UnpublishCourse(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	courseID, err := h.courseID(c)
	if err != nil {
		return err
	}
	expected, err := expectedVersion(c, nil)
	if err != nil {
		return err
	}

	view, err := h.unpublishCourse.Unpublish(c.Context(), inbound.UnpublishCourseInput{
		Actor:           actor,
		CourseID:        courseID,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}

	c.Set("ETag", courseETag(view.Version))
	return response.OK(c, newCourseDetailResponse(view))
}
