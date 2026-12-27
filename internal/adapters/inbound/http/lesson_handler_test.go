package http_test

import (
	"context"
	"encoding/json"
	nethttp "net/http"
	"strings"
	"testing"

	"github.com/seplatform/backend/internal/adapters/inbound/http"
	"github.com/seplatform/backend/internal/config"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
	healthusecase "github.com/seplatform/backend/internal/usecases/health"
)

func newLessonTestServer(t *testing.T, f *fakeLessonPorts) *http.Server {
	t.Helper()
	server, err := http.NewServer(testConfig(config.Test), http.Dependencies{
		Health:        testHealthCheck(),
		Readiness:     healthusecase.NewServiceReadiness(&fakePinger{}),
		PublicCourses: newTestPublicHandler(t, newFakePublicCoursePorts()),
		PublicLessons: newTestPublicLessonHandlerWith(t, f),
		Authenticator: newFakeAuthenticator(),
		Courses:       newTestCourseHandler(t, newFakeCoursePorts()),
		Lessons:       newTestLessonHandlerWith(t, f),
		Sources:       newTestSourceHandler(t),
		Extractions:   newTestExtractionHandler(t),
		Analyses:      newTestAnalysisHandler(t),
		Logger:        testLogger(),
	})
	if err != nil {
		t.Fatalf("build server: %v", err)
	}
	return server
}

func sampleLessonView(version int64) inbound.LessonDetailView {
	published := 1
	return inbound.LessonDetailView{
		ID:                      "lesson-1",
		CourseID:                "course-1",
		ChapterID:               "chapter-1",
		Position:                2,
		Version:                 version,
		CurrentPublishedVersion: &published,
		Versions: []inbound.LessonVersionView{
			{
				Number:       1,
				Title:        "Interfaces",
				Introduction: "Intro",
				Status:       "published",
				Objectives:   []inbound.LessonObjectiveView{{ID: "obj-1", Description: "Explain interfaces", Level: "understand"}},
				Sections:     []inbound.LessonSectionView{{ID: "sec-1", Title: "Overview", Position: 1, Blocks: []inbound.LessonBlockView{{ID: "blk-1", Type: "text", Content: "Hello", Position: 1, Metadata: inbound.LessonBlockMetadataView{Language: "en", Caption: "cap", AltText: "alt", Format: "plain"}}}}},
				CreatedAt:    testTime,
				UpdatedAt:    testTime,
			},
			{
				Number:          2,
				Title:           "Interfaces v2",
				Introduction:    "Intro v2",
				Status:          "rejected",
				RejectionReason: "Add an example",
				Objectives:      []inbound.LessonObjectiveView{},
				Sections:        []inbound.LessonSectionView{},
				CreatedAt:       testTime,
				UpdatedAt:       testTime,
			},
		},
		CreatedAt: testTime,
		UpdatedAt: testTime,
	}
}

type lessonDetailEnvelope struct {
	Data struct {
		ID                      string `json:"id"`
		CourseID                string `json:"course_id"`
		ChapterID               string `json:"chapter_id"`
		Position                int    `json:"position"`
		Version                 int64  `json:"version"`
		CurrentPublishedVersion *int   `json:"current_published_version"`
		Versions                []struct {
			Number          int    `json:"number"`
			Title           string `json:"title"`
			Status          string `json:"status"`
			RejectionReason string `json:"rejection_reason"`
			Objectives      []struct {
				ID          string `json:"id"`
				Description string `json:"description"`
				Level       string `json:"level"`
			} `json:"objectives"`
			Sections []struct {
				ID       string `json:"id"`
				Title    string `json:"title"`
				Position int    `json:"position"`
				Blocks   []struct {
					ID       string `json:"id"`
					Type     string `json:"type"`
					Content  string `json:"content"`
					Position int    `json:"position"`
					Metadata struct {
						Language string `json:"language"`
						Caption  string `json:"caption"`
						AltText  string `json:"alt_text"`
						Format   string `json:"format"`
					} `json:"metadata"`
				} `json:"blocks"`
			} `json:"sections"`
		} `json:"versions"`
	} `json:"data"`
}

func decodeLessonDetail(t *testing.T, res responseResult) lessonDetailEnvelope {
	t.Helper()
	var out lessonDetailEnvelope
	if err := json.Unmarshal(res.body, &out); err != nil {
		t.Fatalf("decode lesson detail: %v (body %s)", err, res.body)
	}
	return out
}

func TestLessonCreateRoute(t *testing.T) {
	f := &fakeLessonPorts{create: func(_ context.Context, in inbound.CreateLessonInput) (inbound.LessonDetailView, error) {
		return sampleLessonView(1), nil
	}}
	server := newLessonTestServer(t, f)

	res := send(t, server, nethttp.MethodPost, "/me/courses/course-1/chapters/chapter-1/lessons", `{"title":"Interfaces","introduction":"Intro"}`, nil)
	if res.status != nethttp.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %s)", res.status, res.body)
	}
	if got := res.header.Get("ETag"); got != `"lesson-1"` {
		t.Fatalf("ETag = %q, want \"lesson-1\"", got)
	}
	in, ok := f.lastInput.(inbound.CreateLessonInput)
	if f.lastOp != "Create" || !ok {
		t.Fatalf("last op = %q, want Create", f.lastOp)
	}
	if in.Actor.UserID != "user-1" || in.CourseID != "course-1" || in.ChapterID != "chapter-1" || in.Title != "Interfaces" || in.Introduction != "Intro" {
		t.Fatalf("input = %+v, want actor, course, chapter and content", in)
	}
	detail := decodeLessonDetail(t, res)
	if detail.Data.ID != "lesson-1" || detail.Data.Version != 1 || len(detail.Data.Versions) != 2 {
		t.Fatalf("detail = %+v, want lesson-1 version 1 with 2 versions", detail.Data)
	}
	if detail.Data.CurrentPublishedVersion == nil || *detail.Data.CurrentPublishedVersion != 1 {
		t.Fatalf("current published version = %v, want 1", detail.Data.CurrentPublishedVersion)
	}
}

func TestLessonAuthorRoutesRequireAuthAndAuthorRole(t *testing.T) {
	f := &fakeLessonPorts{}
	server := newLessonTestServer(t, f)

	res := sendAs(t, server, "", nethttp.MethodPost, "/me/courses/course-1/chapters/chapter-1/lessons", `{"title":"Interfaces"}`, nil)
	if res.status != nethttp.StatusUnauthorized {
		t.Fatalf("status without token = %d, want 401", res.status)
	}

	f.create = func(_ context.Context, _ inbound.CreateLessonInput) (inbound.LessonDetailView, error) {
		return inbound.LessonDetailView{}, customerrors.Forbidden("author_role_required", "the author role is required")
	}
	res = sendAs(t, server, testStudentToken, nethttp.MethodPost, "/me/courses/course-1/chapters/chapter-1/lessons", `{"title":"Interfaces"}`, nil)
	if res.status != nethttp.StatusForbidden {
		t.Fatalf("status for a student = %d, want 403 (body %s)", res.status, res.body)
	}
}

func TestLessonContentRouteUsesIfMatchAndVersionNumber(t *testing.T) {
	f := &fakeLessonPorts{updateContent: func(_ context.Context, in inbound.UpdateLessonDraftContentInput) (inbound.LessonDetailView, error) {
		return sampleLessonView(in.ExpectedVersion + 1), nil
	}}
	server := newLessonTestServer(t, f)

	res := send(t, server, nethttp.MethodPatch, "/me/lessons/lesson-1/versions/2/content", `{"title":"New title","introduction":"New intro"}`,
		map[string]string{"If-Match": `"lesson-5"`})
	if res.status != nethttp.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", res.status, res.body)
	}
	if got := res.header.Get("ETag"); got != `"lesson-6"` {
		t.Fatalf("ETag = %q, want \"lesson-6\"", got)
	}
	in := f.lastInput.(inbound.UpdateLessonDraftContentInput)
	if in.LessonID != "lesson-1" || in.TargetVersion != 2 || in.ExpectedVersion != 5 {
		t.Fatalf("input = %+v, want lesson-1 version 2 and expected 5", in)
	}
	if in.Title == nil || *in.Title != "New title" || in.Introduction == nil || *in.Introduction != "New intro" {
		t.Fatalf("input content = %+v, want title and intro", in)
	}

	// Body expectedVersion works too, and a matching If-Match is accepted.
	before := f.lastOp
	res = send(t, server, nethttp.MethodPatch, "/me/lessons/lesson-1/versions/2/content", `{"title":"New title","expectedVersion":5}`,
		map[string]string{"If-Match": `"lesson-5"`})
	if res.status != nethttp.StatusOK {
		t.Fatalf("status with agreeing versions = %d, want 200 (body %s)", res.status, res.body)
	}
	if f.lastOp != before {
		t.Fatalf("unexpected op change")
	}

	// A mismatching If-Match and body version is refused before the use case.
	f.lastOp = ""
	res = send(t, server, nethttp.MethodPatch, "/me/lessons/lesson-1/versions/2/content", `{"title":"New title","expectedVersion":4}`,
		map[string]string{"If-Match": `"lesson-5"`})
	if res.status != nethttp.StatusBadRequest || !strings.Contains(string(res.body), "version_mismatch") {
		t.Fatalf("mismatch response = %d %s, want 400 version_mismatch", res.status, res.body)
	}
	if f.lastOp != "" {
		t.Fatalf("use case was called for a version mismatch: %q", f.lastOp)
	}

	// A missing expected version is refused.
	res = send(t, server, nethttp.MethodPatch, "/me/lessons/lesson-1/versions/2/content", `{"title":"New title"}`, nil)
	if res.status != nethttp.StatusBadRequest || !strings.Contains(string(res.body), "version_required") {
		t.Fatalf("missing version response = %d %s, want 400 version_required", res.status, res.body)
	}

	// A course ETag is not a lesson ETag.
	res = send(t, server, nethttp.MethodPatch, "/me/lessons/lesson-1/versions/2/content", `{"title":"New title"}`,
		map[string]string{"If-Match": `"course-5"`})
	if res.status != nethttp.StatusBadRequest || !strings.Contains(string(res.body), "version_invalid") {
		t.Fatalf("wrong prefix response = %d %s, want 400 version_invalid", res.status, res.body)
	}

	// A non-numeric version number is refused.
	res = send(t, server, nethttp.MethodPatch, "/me/lessons/lesson-1/versions/abc/content", `{"title":"New title"}`,
		map[string]string{"If-Match": `"lesson-5"`})
	if res.status != nethttp.StatusBadRequest || !strings.Contains(string(res.body), "lesson_version_number_invalid") {
		t.Fatalf("bad version number response = %d %s, want 400 lesson_version_number_invalid", res.status, res.body)
	}
}

func TestLessonLifecycleRouteMapping(t *testing.T) {
	f := &fakeLessonPorts{
		submit: func(_ context.Context, in inbound.SubmitLessonVersionInput) (inbound.LessonDetailView, error) {
			return sampleLessonView(in.ExpectedVersion + 1), nil
		},
		reject: func(_ context.Context, in inbound.RejectLessonVersionInput) (inbound.LessonDetailView, error) {
			return sampleLessonView(in.ExpectedVersion + 1), nil
		},
		publish: func(_ context.Context, in inbound.PublishLessonVersionInput) (inbound.LessonDetailView, error) {
			return sampleLessonView(in.ExpectedVersion + 1), nil
		},
		createDraft: func(_ context.Context, in inbound.CreateLessonDraftInput) (inbound.LessonDetailView, error) {
			return sampleLessonView(in.ExpectedVersion + 1), nil
		},
	}
	server := newLessonTestServer(t, f)

	res := send(t, server, nethttp.MethodPost, "/me/lessons/lesson-1/versions/2/submit", "", map[string]string{"If-Match": `"lesson-3"`})
	if res.status != nethttp.StatusOK {
		t.Fatalf("submit status = %d, want 200 (body %s)", res.status, res.body)
	}
	if in := f.lastInput.(inbound.SubmitLessonVersionInput); in.TargetVersion != 2 || in.ExpectedVersion != 3 || in.LessonID != "lesson-1" {
		t.Fatalf("submit input = %+v, want version 2 and expected 3", in)
	}

	res = send(t, server, nethttp.MethodPost, "/me/lessons/lesson-1/versions/2/reject", `{"reason":"Add an example"}`, map[string]string{"If-Match": `"lesson-3"`})
	if res.status != nethttp.StatusOK {
		t.Fatalf("reject status = %d, want 200 (body %s)", res.status, res.body)
	}
	in := f.lastInput.(inbound.RejectLessonVersionInput)
	if in.Reason != "Add an example" || in.TargetVersion != 2 || in.ExpectedVersion != 3 {
		t.Fatalf("reject input = %+v, want reason and versions", in)
	}
	detail := decodeLessonDetail(t, res)
	if detail.Data.Versions[1].RejectionReason != "Add an example" {
		t.Fatalf("rejection reason in response = %q, want it present", detail.Data.Versions[1].RejectionReason)
	}

	res = send(t, server, nethttp.MethodPost, "/me/lessons/lesson-1/versions/2/publish", "", map[string]string{"If-Match": `"lesson-3"`})
	if res.status != nethttp.StatusOK || f.lastOp != "Publish" {
		t.Fatalf("publish status/op = %d/%q, want 200/Publish (body %s)", res.status, f.lastOp, res.body)
	}

	res = send(t, server, nethttp.MethodPost, "/me/lessons/lesson-1/drafts", "", map[string]string{"If-Match": `"lesson-3"`})
	if res.status != nethttp.StatusCreated || f.lastOp != "CreateDraft" {
		t.Fatalf("create draft status/op = %d/%q, want 201/CreateDraft (body %s)", res.status, f.lastOp, res.body)
	}

	// A missing If-Match on a lifecycle route is refused.
	res = send(t, server, nethttp.MethodPost, "/me/lessons/lesson-1/versions/2/submit", "", nil)
	if res.status != nethttp.StatusBadRequest || !strings.Contains(string(res.body), "version_required") {
		t.Fatalf("missing If-Match response = %d %s, want 400 version_required", res.status, res.body)
	}
}

func TestLessonBlockRouteMapsMetadata(t *testing.T) {
	f := &fakeLessonPorts{addBlock: func(_ context.Context, in inbound.AddLessonBlockInput) (inbound.LessonDetailView, error) {
		return sampleLessonView(in.ExpectedVersion + 1), nil
	}}
	server := newLessonTestServer(t, f)

	body := `{"type":"code","content":"fmt.Println()","metadata":{"language":"go","caption":"Cap","altText":"Alt","format":"snippet"}}`
	res := send(t, server, nethttp.MethodPost, "/me/lessons/lesson-1/versions/1/sections/sec-1/blocks", body, map[string]string{"If-Match": `"lesson-2"`})
	if res.status != nethttp.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %s)", res.status, res.body)
	}
	in := f.lastInput.(inbound.AddLessonBlockInput)
	if in.SectionID != "sec-1" || in.BlockType != "code" || in.Content != "fmt.Println()" || in.TargetVersion != 1 || in.ExpectedVersion != 2 {
		t.Fatalf("input = %+v, want section, type, content and versions", in)
	}
	if in.Metadata.Language != "go" || in.Metadata.Caption != "Cap" || in.Metadata.AltText != "Alt" || in.Metadata.Format != "snippet" {
		t.Fatalf("metadata = %+v, want mapped metadata", in.Metadata)
	}

	detail := decodeLessonDetail(t, res)
	block := detail.Data.Versions[0].Sections[0].Blocks[0]
	if block.Metadata.AltText != "alt" || block.Metadata.Language != "en" || block.Metadata.Format != "plain" {
		t.Fatalf("response metadata = %+v, want alt_text, language, format", block.Metadata)
	}
}

func TestPublicLessonRoutesNeedNoAuthAndHideAuthorFields(t *testing.T) {
	f := &fakeLessonPorts{
		listPublic: func(_ context.Context, in inbound.ListPublicLessonsByChapterInput) (inbound.PublicLessonList, error) {
			return inbound.PublicLessonList{
				Items:    []inbound.PublicLessonListItem{{ID: "lesson-1", Title: "Interfaces", Position: 1, UpdatedAt: testTime}},
				Total:    1,
				Page:     in.Page,
				PageSize: in.PageSize,
			}, nil
		},
		getPublic: func(_ context.Context, in inbound.GetPublicLessonInput) (inbound.PublicLessonDetailView, error) {
			if in.LessonID != "lesson-1" {
				return inbound.PublicLessonDetailView{}, customerrors.NotFound("lesson_not_found", "lesson was not found")
			}
			return inbound.PublicLessonDetailView{
				ID:               "lesson-1",
				CourseID:         "course-1",
				ChapterID:        "chapter-1",
				Title:            "Interfaces",
				Introduction:     "Intro",
				PublishedVersion: 1,
				Objectives:       []inbound.LessonObjectiveView{{ID: "obj-1", Description: "Explain interfaces", Level: "understand"}},
				Sections:         []inbound.LessonSectionView{{ID: "sec-1", Title: "Overview", Position: 1, Blocks: []inbound.LessonBlockView{{ID: "blk-1", Type: "text", Content: "Hello", Position: 1, Metadata: inbound.LessonBlockMetadataView{Language: "en"}}}}},
				UpdatedAt:        testTime,
			}, nil
		},
	}
	server := newLessonTestServer(t, f)

	res := sendAs(t, server, "", nethttp.MethodGet, "/public/courses/course-1/chapters/chapter-1/lessons?page=2&pageSize=5", "", nil)
	if res.status != nethttp.StatusOK {
		t.Fatalf("public list status = %d, want 200 (body %s)", res.status, res.body)
	}
	in := f.lastInput.(inbound.ListPublicLessonsByChapterInput)
	if in.CourseID != "course-1" || in.ChapterID != "chapter-1" || in.Page != 2 || in.PageSize != 5 {
		t.Fatalf("public list input = %+v, want course, chapter and paging", in)
	}
	var listBody struct {
		Data struct {
			Items    []map[string]any `json:"items"`
			Total    int              `json:"total"`
			Page     int              `json:"page"`
			PageSize int              `json:"page_size"`
		} `json:"data"`
	}
	if err := json.Unmarshal(res.body, &listBody); err != nil {
		t.Fatalf("decode public list: %v", err)
	}
	if listBody.Data.Total != 1 || listBody.Data.Page != 2 || listBody.Data.PageSize != 5 || len(listBody.Data.Items) != 1 {
		t.Fatalf("public list body = %+v, want one item on page 2", listBody.Data)
	}
	item := listBody.Data.Items[0]
	if item["id"] != "lesson-1" || item["title"] != "Interfaces" {
		t.Fatalf("public list item = %v, want id and title", item)
	}
	for _, forbidden := range []string{"status", "version", "versions", "rejection_reason", "current_published_version", "objective_count"} {
		if _, exists := item[forbidden]; exists {
			t.Fatalf("public list item holds author field %q: %v", forbidden, item)
		}
	}

	res = sendAs(t, server, "", nethttp.MethodGet, "/public/lessons/lesson-1", "", nil)
	if res.status != nethttp.StatusOK {
		t.Fatalf("public get status = %d, want 200 (body %s)", res.status, res.body)
	}
	var detail struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(res.body, &detail); err != nil {
		t.Fatalf("decode public detail: %v", err)
	}
	if detail.Data["id"] != "lesson-1" || detail.Data["published_version"] != float64(1) || detail.Data["title"] != "Interfaces" {
		t.Fatalf("public detail = %v, want published version 1 content", detail.Data)
	}
	for _, forbidden := range []string{"status", "versions", "rejection_reason", "version"} {
		if _, exists := detail.Data[forbidden]; exists {
			t.Fatalf("public detail holds author field %q: %v", forbidden, detail.Data)
		}
	}

	res = sendAs(t, server, "", nethttp.MethodGet, "/public/lessons/missing", "", nil)
	if res.status != nethttp.StatusNotFound || !strings.Contains(string(res.body), "lesson_not_found") {
		t.Fatalf("public missing response = %d %s, want 404 lesson_not_found", res.status, res.body)
	}
}
