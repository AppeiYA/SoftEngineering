package http

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
	"github.com/seplatform/backend/internal/shared/response"
)

// lessonETagPrefix is the stable part of the lesson ETag. A lesson at
// aggregate version 4 has the ETag "lesson-4".
const lessonETagPrefix = "lesson-"

// LessonHandler translates HTTP requests for the author lesson operations
// into calls to the lesson use cases and maps the results back to JSON. It
// holds no business logic.
type LessonHandler struct {
	lessons inbound.LessonAuthor
}

// NewLessonHandler builds the handler and refuses a missing use case, so a
// route group is never registered half wired.
func NewLessonHandler(lessons inbound.LessonAuthor) (*LessonHandler, error) {
	if lessons == nil {
		return nil, fmt.Errorf("http: lesson handler is missing the author use cases")
	}
	return &LessonHandler{lessons: lessons}, nil
}

type createLessonRequest struct {
	Title        string `json:"title"`
	Introduction string `json:"introduction"`
}

type updateLessonContentRequest struct {
	Title           *string `json:"title"`
	Introduction    *string `json:"introduction"`
	ExpectedVersion *int64  `json:"expectedVersion"`
}

type lessonObjectiveRequest struct {
	Description     string `json:"description"`
	Level           string `json:"level"`
	ExpectedVersion *int64 `json:"expectedVersion"`
}

type lessonSectionRequest struct {
	Title           string `json:"title"`
	ExpectedVersion *int64 `json:"expectedVersion"`
}

type lessonMoveRequest struct {
	Position        int    `json:"position"`
	ExpectedVersion *int64 `json:"expectedVersion"`
}

type lessonBlockMetadataRequest struct {
	Language string `json:"language"`
	Caption  string `json:"caption"`
	AltText  string `json:"altText"`
	Format   string `json:"format"`
}

type lessonBlockRequest struct {
	BlockType       string                      `json:"type"`
	Content         string                      `json:"content"`
	Metadata        *lessonBlockMetadataRequest `json:"metadata"`
	ExpectedVersion *int64                      `json:"expectedVersion"`
}

type rejectLessonVersionRequest struct {
	Reason          string `json:"reason"`
	ExpectedVersion *int64 `json:"expectedVersion"`
}

type lessonObjectiveResponse struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	Level       string `json:"level"`
}

type lessonBlockMetadataResponse struct {
	Language string `json:"language"`
	Caption  string `json:"caption"`
	AltText  string `json:"alt_text"`
	Format   string `json:"format"`
}

type lessonBlockResponse struct {
	ID       string                      `json:"id"`
	Type     string                      `json:"type"`
	Content  string                      `json:"content"`
	Position int                         `json:"position"`
	Metadata lessonBlockMetadataResponse `json:"metadata"`
}

type lessonSectionResponse struct {
	ID       string                `json:"id"`
	Title    string                `json:"title"`
	Position int                   `json:"position"`
	Blocks   []lessonBlockResponse `json:"blocks"`
}

type lessonVersionResponse struct {
	Number          int                       `json:"number"`
	Title           string                    `json:"title"`
	Introduction    string                    `json:"introduction"`
	Status          string                    `json:"status"`
	RejectionReason string                    `json:"rejection_reason,omitempty"`
	Objectives      []lessonObjectiveResponse `json:"objectives"`
	Sections        []lessonSectionResponse   `json:"sections"`
	CreatedAt       time.Time                 `json:"created_at"`
	UpdatedAt       time.Time                 `json:"updated_at"`
}

type lessonDetailResponse struct {
	ID                      string                  `json:"id"`
	CourseID                string                  `json:"course_id"`
	ChapterID               string                  `json:"chapter_id"`
	Position                int                     `json:"position"`
	Version                 int64                   `json:"version"`
	CurrentPublishedVersion *int                    `json:"current_published_version"`
	Versions                []lessonVersionResponse `json:"versions"`
	CreatedAt               time.Time               `json:"created_at"`
	UpdatedAt               time.Time               `json:"updated_at"`
}

type lessonListItemResponse struct {
	ID                      string    `json:"id"`
	ChapterID               string    `json:"chapter_id"`
	Position                int       `json:"position"`
	Version                 int64     `json:"version"`
	CurrentPublishedVersion *int      `json:"current_published_version"`
	VersionNumbers          []int     `json:"version_numbers"`
	CreatedAt               time.Time `json:"created_at"`
	UpdatedAt               time.Time `json:"updated_at"`
}

type lessonListResponse struct {
	Items    []lessonListItemResponse `json:"items"`
	Total    int                      `json:"total"`
	Page     int                      `json:"page"`
	PageSize int                      `json:"page_size"`
}

func newLessonDetailResponse(view inbound.LessonDetailView) lessonDetailResponse {
	versions := make([]lessonVersionResponse, 0, len(view.Versions))
	for _, v := range view.Versions {
		versions = append(versions, newLessonVersionResponse(v))
	}
	return lessonDetailResponse{
		ID:                      view.ID,
		CourseID:                view.CourseID,
		ChapterID:               view.ChapterID,
		Position:                view.Position,
		Version:                 view.Version,
		CurrentPublishedVersion: view.CurrentPublishedVersion,
		Versions:                versions,
		CreatedAt:               view.CreatedAt.UTC(),
		UpdatedAt:               view.UpdatedAt.UTC(),
	}
}

func newLessonVersionResponse(v inbound.LessonVersionView) lessonVersionResponse {
	return lessonVersionResponse{
		Number:          v.Number,
		Title:           v.Title,
		Introduction:    v.Introduction,
		Status:          v.Status,
		RejectionReason: v.RejectionReason,
		Objectives:      newLessonObjectiveResponses(v.Objectives),
		Sections:        newLessonSectionResponses(v.Sections),
		CreatedAt:       v.CreatedAt.UTC(),
		UpdatedAt:       v.UpdatedAt.UTC(),
	}
}

func newLessonObjectiveResponses(objectives []inbound.LessonObjectiveView) []lessonObjectiveResponse {
	out := make([]lessonObjectiveResponse, 0, len(objectives))
	for _, o := range objectives {
		out = append(out, lessonObjectiveResponse{ID: o.ID, Description: o.Description, Level: o.Level})
	}
	return out
}

func newLessonSectionResponses(sections []inbound.LessonSectionView) []lessonSectionResponse {
	out := make([]lessonSectionResponse, 0, len(sections))
	for _, s := range sections {
		blocks := make([]lessonBlockResponse, 0, len(s.Blocks))
		for _, b := range s.Blocks {
			blocks = append(blocks, lessonBlockResponse{
				ID:       b.ID,
				Type:     b.Type,
				Content:  b.Content,
				Position: b.Position,
				Metadata: lessonBlockMetadataResponse{
					Language: b.Metadata.Language,
					Caption:  b.Metadata.Caption,
					AltText:  b.Metadata.AltText,
					Format:   b.Metadata.Format,
				},
			})
		}
		out = append(out, lessonSectionResponse{ID: s.ID, Title: s.Title, Position: s.Position, Blocks: blocks})
	}
	return out
}

func newLessonListResponse(list inbound.LessonList) lessonListResponse {
	items := make([]lessonListItemResponse, 0, len(list.Items))
	for _, item := range list.Items {
		numbers := make([]int, len(item.VersionNumbers))
		copy(numbers, item.VersionNumbers)
		items = append(items, lessonListItemResponse{
			ID:                      item.ID,
			ChapterID:               item.ChapterID,
			Position:                item.Position,
			Version:                 item.Version,
			CurrentPublishedVersion: item.CurrentPublishedVersion,
			VersionNumbers:          numbers,
			CreatedAt:               item.CreatedAt.UTC(),
			UpdatedAt:               item.UpdatedAt.UTC(),
		})
	}
	return lessonListResponse{Items: items, Total: list.Total, Page: list.Page, PageSize: list.PageSize}
}

func lessonETag(version int64) string {
	return `"` + lessonETagPrefix + strconv.FormatInt(version, 10) + `"`
}

func parseLessonIfMatch(raw string) (int64, error) {
	value := strings.TrimSpace(raw)
	example := `If-Match must be a quoted lesson ETag such as "lesson-4"`
	if len(value) < 2 || value[0] != '"' || value[len(value)-1] != '"' {
		return 0, customerrors.Invalid("version_invalid", example)
	}
	inner := value[1 : len(value)-1]
	if !strings.HasPrefix(inner, lessonETagPrefix) {
		return 0, customerrors.Invalid("version_invalid", example)
	}
	version, err := strconv.ParseInt(strings.TrimPrefix(inner, lessonETagPrefix), 10, 64)
	if err != nil || version < 1 {
		return 0, customerrors.Invalid("version_invalid", example)
	}
	return version, nil
}

// lessonExpectedVersion reads the expected lesson aggregate version from
// If-Match or the body expectedVersion field. Both may be sent only when they
// agree.
func lessonExpectedVersion(c fiber.Ctx, bodyValue *int64) (int64, error) {
	rawHeader := strings.TrimSpace(c.Get(ifMatchHeader))
	var headerVersion int64
	hasHeader := rawHeader != ""
	if hasHeader {
		version, err := parseLessonIfMatch(rawHeader)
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

func lessonIDParam(c fiber.Ctx) (string, error) {
	return requirePathParam(c, "lessonID", "lesson_id_invalid", "lesson id is required")
}

func lessonSectionIDParam(c fiber.Ctx) (string, error) {
	return requirePathParam(c, "sectionID", "lesson_section_id_invalid", "section id is required")
}

func lessonVersionParam(c fiber.Ctx) (int, error) {
	raw := strings.TrimSpace(c.Params("versionNumber"))
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 {
		return 0, customerrors.Invalid("lesson_version_number_invalid", "versionNumber must be a positive integer")
	}
	return value, nil
}

// Create handles POST /me/courses/:courseID/chapters/:chapterID/lessons.
func (h *LessonHandler) Create(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	courseID, err := requirePathParam(c, "courseID", "course_id_invalid", "course id is required")
	if err != nil {
		return err
	}
	chapterID, err := requirePathParam(c, "chapterID", "chapter_id_invalid", "chapter id is required")
	if err != nil {
		return err
	}
	var req createLessonRequest
	if err := decodeJSON(c, &req); err != nil {
		return err
	}

	view, err := h.lessons.Create(c.Context(), inbound.CreateLessonInput{
		Actor:        actor,
		CourseID:     courseID,
		ChapterID:    chapterID,
		Title:        req.Title,
		Introduction: req.Introduction,
	})
	if err != nil {
		return err
	}
	c.Set("ETag", lessonETag(view.Version))
	return response.Created(c, newLessonDetailResponse(view))
}

// ListByChapter handles GET /me/courses/:courseID/chapters/:chapterID/lessons.
func (h *LessonHandler) ListByChapter(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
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

	list, err := h.lessons.ListByChapter(c.Context(), inbound.ListLessonsByChapterInput{
		Actor:     actor,
		CourseID:  courseID,
		ChapterID: chapterID,
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		return err
	}
	return response.OK(c, newLessonListResponse(list))
}

// Get handles GET /me/lessons/:lessonID.
func (h *LessonHandler) Get(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	lessonID, err := lessonIDParam(c)
	if err != nil {
		return err
	}
	view, err := h.lessons.Get(c.Context(), inbound.GetLessonInput{Actor: actor, LessonID: lessonID})
	if err != nil {
		return err
	}
	c.Set("ETag", lessonETag(view.Version))
	return response.OK(c, newLessonDetailResponse(view))
}

// UpdateDraftContent handles
// PATCH /me/lessons/:lessonID/versions/:versionNumber/content.
func (h *LessonHandler) UpdateDraftContent(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	lessonID, err := lessonIDParam(c)
	if err != nil {
		return err
	}
	version, err := lessonVersionParam(c)
	if err != nil {
		return err
	}
	var req updateLessonContentRequest
	if err := decodeJSON(c, &req); err != nil {
		return err
	}
	expected, err := lessonExpectedVersion(c, req.ExpectedVersion)
	if err != nil {
		return err
	}

	view, err := h.lessons.UpdateDraftContent(c.Context(), inbound.UpdateLessonDraftContentInput{
		Actor:           actor,
		LessonID:        lessonID,
		TargetVersion:   version,
		Title:           req.Title,
		Introduction:    req.Introduction,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}
	c.Set("ETag", lessonETag(view.Version))
	return response.OK(c, newLessonDetailResponse(view))
}

// AddObjective handles
// POST /me/lessons/:lessonID/versions/:versionNumber/objectives.
func (h *LessonHandler) AddObjective(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	lessonID, err := lessonIDParam(c)
	if err != nil {
		return err
	}
	version, err := lessonVersionParam(c)
	if err != nil {
		return err
	}
	var req lessonObjectiveRequest
	if err := decodeJSON(c, &req); err != nil {
		return err
	}
	expected, err := lessonExpectedVersion(c, req.ExpectedVersion)
	if err != nil {
		return err
	}

	view, err := h.lessons.AddObjective(c.Context(), inbound.AddLessonObjectiveInput{
		Actor:           actor,
		LessonID:        lessonID,
		TargetVersion:   version,
		Description:     req.Description,
		Level:           req.Level,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}
	c.Set("ETag", lessonETag(view.Version))
	return response.Created(c, newLessonDetailResponse(view))
}

// UpdateObjective handles
// PATCH /me/lessons/:lessonID/versions/:versionNumber/objectives/:objectiveID.
func (h *LessonHandler) UpdateObjective(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	lessonID, err := lessonIDParam(c)
	if err != nil {
		return err
	}
	version, err := lessonVersionParam(c)
	if err != nil {
		return err
	}
	objectiveID, err := requirePathParam(c, "objectiveID", "lesson_objective_id_invalid", "objective id is required")
	if err != nil {
		return err
	}
	var req lessonObjectiveRequest
	if err := decodeJSON(c, &req); err != nil {
		return err
	}
	expected, err := lessonExpectedVersion(c, req.ExpectedVersion)
	if err != nil {
		return err
	}

	view, err := h.lessons.UpdateObjective(c.Context(), inbound.UpdateLessonObjectiveInput{
		Actor:           actor,
		LessonID:        lessonID,
		TargetVersion:   version,
		ObjectiveID:     objectiveID,
		Description:     req.Description,
		Level:           req.Level,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}
	c.Set("ETag", lessonETag(view.Version))
	return response.OK(c, newLessonDetailResponse(view))
}

// RemoveObjective handles
// DELETE /me/lessons/:lessonID/versions/:versionNumber/objectives/:objectiveID.
func (h *LessonHandler) RemoveObjective(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	lessonID, err := lessonIDParam(c)
	if err != nil {
		return err
	}
	version, err := lessonVersionParam(c)
	if err != nil {
		return err
	}
	objectiveID, err := requirePathParam(c, "objectiveID", "lesson_objective_id_invalid", "objective id is required")
	if err != nil {
		return err
	}
	expected, err := lessonExpectedVersion(c, nil)
	if err != nil {
		return err
	}

	view, err := h.lessons.RemoveObjective(c.Context(), inbound.RemoveLessonObjectiveInput{
		Actor:           actor,
		LessonID:        lessonID,
		TargetVersion:   version,
		ObjectiveID:     objectiveID,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}
	c.Set("ETag", lessonETag(view.Version))
	return response.OK(c, newLessonDetailResponse(view))
}

// AddSection handles
// POST /me/lessons/:lessonID/versions/:versionNumber/sections.
func (h *LessonHandler) AddSection(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	lessonID, err := lessonIDParam(c)
	if err != nil {
		return err
	}
	version, err := lessonVersionParam(c)
	if err != nil {
		return err
	}
	var req lessonSectionRequest
	if err := decodeJSON(c, &req); err != nil {
		return err
	}
	expected, err := lessonExpectedVersion(c, req.ExpectedVersion)
	if err != nil {
		return err
	}

	view, err := h.lessons.AddSection(c.Context(), inbound.AddLessonSectionInput{
		Actor:           actor,
		LessonID:        lessonID,
		TargetVersion:   version,
		Title:           req.Title,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}
	c.Set("ETag", lessonETag(view.Version))
	return response.Created(c, newLessonDetailResponse(view))
}

// RenameSection handles
// PATCH /me/lessons/:lessonID/versions/:versionNumber/sections/:sectionID.
func (h *LessonHandler) RenameSection(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	lessonID, err := lessonIDParam(c)
	if err != nil {
		return err
	}
	version, err := lessonVersionParam(c)
	if err != nil {
		return err
	}
	sectionID, err := lessonSectionIDParam(c)
	if err != nil {
		return err
	}
	var req lessonSectionRequest
	if err := decodeJSON(c, &req); err != nil {
		return err
	}
	expected, err := lessonExpectedVersion(c, req.ExpectedVersion)
	if err != nil {
		return err
	}

	view, err := h.lessons.RenameSection(c.Context(), inbound.RenameLessonSectionInput{
		Actor:           actor,
		LessonID:        lessonID,
		TargetVersion:   version,
		SectionID:       sectionID,
		Title:           req.Title,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}
	c.Set("ETag", lessonETag(view.Version))
	return response.OK(c, newLessonDetailResponse(view))
}

// MoveSection handles
// POST /me/lessons/:lessonID/versions/:versionNumber/sections/:sectionID/move.
func (h *LessonHandler) MoveSection(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	lessonID, err := lessonIDParam(c)
	if err != nil {
		return err
	}
	version, err := lessonVersionParam(c)
	if err != nil {
		return err
	}
	sectionID, err := lessonSectionIDParam(c)
	if err != nil {
		return err
	}
	var req lessonMoveRequest
	if err := decodeJSON(c, &req); err != nil {
		return err
	}
	expected, err := lessonExpectedVersion(c, req.ExpectedVersion)
	if err != nil {
		return err
	}

	view, err := h.lessons.MoveSection(c.Context(), inbound.MoveLessonSectionInput{
		Actor:           actor,
		LessonID:        lessonID,
		TargetVersion:   version,
		SectionID:       sectionID,
		Position:        req.Position,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}
	c.Set("ETag", lessonETag(view.Version))
	return response.OK(c, newLessonDetailResponse(view))
}

// RemoveSection handles
// DELETE /me/lessons/:lessonID/versions/:versionNumber/sections/:sectionID.
func (h *LessonHandler) RemoveSection(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	lessonID, err := lessonIDParam(c)
	if err != nil {
		return err
	}
	version, err := lessonVersionParam(c)
	if err != nil {
		return err
	}
	sectionID, err := lessonSectionIDParam(c)
	if err != nil {
		return err
	}
	expected, err := lessonExpectedVersion(c, nil)
	if err != nil {
		return err
	}

	view, err := h.lessons.RemoveSection(c.Context(), inbound.RemoveLessonSectionInput{
		Actor:           actor,
		LessonID:        lessonID,
		TargetVersion:   version,
		SectionID:       sectionID,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}
	c.Set("ETag", lessonETag(view.Version))
	return response.OK(c, newLessonDetailResponse(view))
}

// AddBlock handles
// POST /me/lessons/:lessonID/versions/:versionNumber/sections/:sectionID/blocks.
func (h *LessonHandler) AddBlock(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	lessonID, err := lessonIDParam(c)
	if err != nil {
		return err
	}
	version, err := lessonVersionParam(c)
	if err != nil {
		return err
	}
	sectionID, err := lessonSectionIDParam(c)
	if err != nil {
		return err
	}
	var req lessonBlockRequest
	if err := decodeJSON(c, &req); err != nil {
		return err
	}
	expected, err := lessonExpectedVersion(c, req.ExpectedVersion)
	if err != nil {
		return err
	}

	view, err := h.lessons.AddBlock(c.Context(), inbound.AddLessonBlockInput{
		Actor:           actor,
		LessonID:        lessonID,
		TargetVersion:   version,
		SectionID:       sectionID,
		BlockType:       req.BlockType,
		Content:         req.Content,
		Metadata:        blockMetadataInput(req.Metadata),
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}
	c.Set("ETag", lessonETag(view.Version))
	return response.Created(c, newLessonDetailResponse(view))
}

// UpdateBlock handles
// PATCH /me/lessons/:lessonID/versions/:versionNumber/sections/:sectionID/blocks/:blockID.
func (h *LessonHandler) UpdateBlock(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	lessonID, err := lessonIDParam(c)
	if err != nil {
		return err
	}
	version, err := lessonVersionParam(c)
	if err != nil {
		return err
	}
	sectionID, err := lessonSectionIDParam(c)
	if err != nil {
		return err
	}
	blockID, err := requirePathParam(c, "blockID", "lesson_block_id_invalid", "block id is required")
	if err != nil {
		return err
	}
	var req lessonBlockRequest
	if err := decodeJSON(c, &req); err != nil {
		return err
	}
	expected, err := lessonExpectedVersion(c, req.ExpectedVersion)
	if err != nil {
		return err
	}

	view, err := h.lessons.UpdateBlock(c.Context(), inbound.UpdateLessonBlockInput{
		Actor:           actor,
		LessonID:        lessonID,
		TargetVersion:   version,
		SectionID:       sectionID,
		BlockID:         blockID,
		BlockType:       req.BlockType,
		Content:         req.Content,
		Metadata:        blockMetadataInput(req.Metadata),
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}
	c.Set("ETag", lessonETag(view.Version))
	return response.OK(c, newLessonDetailResponse(view))
}

// MoveBlock handles
// POST /me/lessons/:lessonID/versions/:versionNumber/sections/:sectionID/blocks/:blockID/move.
func (h *LessonHandler) MoveBlock(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	lessonID, err := lessonIDParam(c)
	if err != nil {
		return err
	}
	version, err := lessonVersionParam(c)
	if err != nil {
		return err
	}
	sectionID, err := lessonSectionIDParam(c)
	if err != nil {
		return err
	}
	blockID, err := requirePathParam(c, "blockID", "lesson_block_id_invalid", "block id is required")
	if err != nil {
		return err
	}
	var req lessonMoveRequest
	if err := decodeJSON(c, &req); err != nil {
		return err
	}
	expected, err := lessonExpectedVersion(c, req.ExpectedVersion)
	if err != nil {
		return err
	}

	view, err := h.lessons.MoveBlock(c.Context(), inbound.MoveLessonBlockInput{
		Actor:           actor,
		LessonID:        lessonID,
		TargetVersion:   version,
		SectionID:       sectionID,
		BlockID:         blockID,
		Position:        req.Position,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}
	c.Set("ETag", lessonETag(view.Version))
	return response.OK(c, newLessonDetailResponse(view))
}

// RemoveBlock handles
// DELETE /me/lessons/:lessonID/versions/:versionNumber/sections/:sectionID/blocks/:blockID.
func (h *LessonHandler) RemoveBlock(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	lessonID, err := lessonIDParam(c)
	if err != nil {
		return err
	}
	version, err := lessonVersionParam(c)
	if err != nil {
		return err
	}
	sectionID, err := lessonSectionIDParam(c)
	if err != nil {
		return err
	}
	blockID, err := requirePathParam(c, "blockID", "lesson_block_id_invalid", "block id is required")
	if err != nil {
		return err
	}
	expected, err := lessonExpectedVersion(c, nil)
	if err != nil {
		return err
	}

	view, err := h.lessons.RemoveBlock(c.Context(), inbound.RemoveLessonBlockInput{
		Actor:           actor,
		LessonID:        lessonID,
		TargetVersion:   version,
		SectionID:       sectionID,
		BlockID:         blockID,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}
	c.Set("ETag", lessonETag(view.Version))
	return response.OK(c, newLessonDetailResponse(view))
}

func blockMetadataInput(m *lessonBlockMetadataRequest) inbound.LessonBlockMetadataInput {
	if m == nil {
		return inbound.LessonBlockMetadataInput{}
	}
	return inbound.LessonBlockMetadataInput{
		Language: m.Language,
		Caption:  m.Caption,
		AltText:  m.AltText,
		Format:   m.Format,
	}
}

// SubmitForReview handles
// POST /me/lessons/:lessonID/versions/:versionNumber/submit.
func (h *LessonHandler) SubmitForReview(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	lessonID, err := lessonIDParam(c)
	if err != nil {
		return err
	}
	version, err := lessonVersionParam(c)
	if err != nil {
		return err
	}
	expected, err := lessonExpectedVersion(c, nil)
	if err != nil {
		return err
	}

	view, err := h.lessons.SubmitForReview(c.Context(), inbound.SubmitLessonVersionInput{
		Actor:           actor,
		LessonID:        lessonID,
		TargetVersion:   version,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}
	c.Set("ETag", lessonETag(view.Version))
	return response.OK(c, newLessonDetailResponse(view))
}

// Approve handles
// POST /me/lessons/:lessonID/versions/:versionNumber/approve.
func (h *LessonHandler) Approve(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	lessonID, err := lessonIDParam(c)
	if err != nil {
		return err
	}
	version, err := lessonVersionParam(c)
	if err != nil {
		return err
	}
	expected, err := lessonExpectedVersion(c, nil)
	if err != nil {
		return err
	}

	view, err := h.lessons.Approve(c.Context(), inbound.ApproveLessonVersionInput{
		Actor:           actor,
		LessonID:        lessonID,
		TargetVersion:   version,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}
	c.Set("ETag", lessonETag(view.Version))
	return response.OK(c, newLessonDetailResponse(view))
}

// Reject handles
// POST /me/lessons/:lessonID/versions/:versionNumber/reject.
func (h *LessonHandler) Reject(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	lessonID, err := lessonIDParam(c)
	if err != nil {
		return err
	}
	version, err := lessonVersionParam(c)
	if err != nil {
		return err
	}
	var req rejectLessonVersionRequest
	if err := decodeJSON(c, &req); err != nil {
		return err
	}
	expected, err := lessonExpectedVersion(c, req.ExpectedVersion)
	if err != nil {
		return err
	}

	view, err := h.lessons.Reject(c.Context(), inbound.RejectLessonVersionInput{
		Actor:           actor,
		LessonID:        lessonID,
		TargetVersion:   version,
		Reason:          req.Reason,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}
	c.Set("ETag", lessonETag(view.Version))
	return response.OK(c, newLessonDetailResponse(view))
}

// ReturnToDraft handles
// POST /me/lessons/:lessonID/versions/:versionNumber/return-to-draft.
func (h *LessonHandler) ReturnToDraft(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	lessonID, err := lessonIDParam(c)
	if err != nil {
		return err
	}
	version, err := lessonVersionParam(c)
	if err != nil {
		return err
	}
	expected, err := lessonExpectedVersion(c, nil)
	if err != nil {
		return err
	}

	view, err := h.lessons.ReturnToDraft(c.Context(), inbound.ReturnLessonVersionToDraftInput{
		Actor:           actor,
		LessonID:        lessonID,
		TargetVersion:   version,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}
	c.Set("ETag", lessonETag(view.Version))
	return response.OK(c, newLessonDetailResponse(view))
}

// Publish handles
// POST /me/lessons/:lessonID/versions/:versionNumber/publish.
func (h *LessonHandler) Publish(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	lessonID, err := lessonIDParam(c)
	if err != nil {
		return err
	}
	version, err := lessonVersionParam(c)
	if err != nil {
		return err
	}
	expected, err := lessonExpectedVersion(c, nil)
	if err != nil {
		return err
	}

	view, err := h.lessons.Publish(c.Context(), inbound.PublishLessonVersionInput{
		Actor:           actor,
		LessonID:        lessonID,
		TargetVersion:   version,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}
	c.Set("ETag", lessonETag(view.Version))
	return response.OK(c, newLessonDetailResponse(view))
}

// CreateDraft handles POST /me/lessons/:lessonID/drafts.
func (h *LessonHandler) CreateDraft(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	lessonID, err := lessonIDParam(c)
	if err != nil {
		return err
	}
	expected, err := lessonExpectedVersion(c, nil)
	if err != nil {
		return err
	}

	view, err := h.lessons.CreateDraft(c.Context(), inbound.CreateLessonDraftInput{
		Actor:           actor,
		LessonID:        lessonID,
		ExpectedVersion: expected,
	})
	if err != nil {
		return err
	}
	c.Set("ETag", lessonETag(view.Version))
	return response.Created(c, newLessonDetailResponse(view))
}
