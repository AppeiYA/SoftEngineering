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

func samplePublicListItem() inbound.PublicCourseListItem {
	return inbound.PublicCourseListItem{
		ID:           "course-1",
		Title:        "Go Basics",
		Summary:      "An introduction.",
		ChapterCount: 2,
		UpdatedAt:    testTime,
	}
}

func samplePublicDetail() inbound.PublicCourseDetailView {
	return inbound.PublicCourseDetailView{
		ID:      "course-1",
		Title:   "Go Basics",
		Summary: "An introduction.",
		Chapters: []inbound.PublicChapterView{
			{ID: "chapter-1", Title: "Chapter 1", Position: 1},
			{ID: "chapter-2", Title: "Chapter 2", Position: 2},
		},
		UpdatedAt: testTime,
	}
}

type fakePublicCoursePorts struct {
	lastOp    string
	lastInput any

	list func(context.Context, inbound.ListPublicCoursesInput) (inbound.PublicCourseList, error)
	get  func(context.Context, inbound.GetPublicCourseInput) (inbound.PublicCourseDetailView, error)
}

func newFakePublicCoursePorts() *fakePublicCoursePorts {
	f := &fakePublicCoursePorts{}
	f.list = func(context.Context, inbound.ListPublicCoursesInput) (inbound.PublicCourseList, error) {
		return inbound.PublicCourseList{
			Items:    []inbound.PublicCourseListItem{samplePublicListItem()},
			Total:    1,
			Page:     1,
			PageSize: 20,
		}, nil
	}
	f.get = func(context.Context, inbound.GetPublicCourseInput) (inbound.PublicCourseDetailView, error) {
		return samplePublicDetail(), nil
	}
	return f
}

func (f *fakePublicCoursePorts) List(ctx context.Context, in inbound.ListPublicCoursesInput) (inbound.PublicCourseList, error) {
	f.lastOp, f.lastInput = "List", in
	return f.list(ctx, in)
}

func (f *fakePublicCoursePorts) Get(ctx context.Context, in inbound.GetPublicCourseInput) (inbound.PublicCourseDetailView, error) {
	f.lastOp, f.lastInput = "Get", in
	return f.get(ctx, in)
}

func newTestPublicHandler(t *testing.T, f *fakePublicCoursePorts) *http.PublicCourseHandler {
	t.Helper()

	handler, err := http.NewPublicCourseHandler(http.PublicCourseDependencies{
		List: f,
		Get:  f,
	})
	if err != nil {
		t.Fatalf("build public course handler: %v", err)
	}
	return handler
}

// newPublicOnlyTestServer builds a full server with health, readiness, the
// public catalog routes and the authenticated author routes. The public tests
// send no credentials, so they prove that the public routes stay open while
// the author routes need authentication.
func newPublicOnlyTestServer(t *testing.T, f *fakePublicCoursePorts) *http.Server {
	t.Helper()

	server, err := http.NewServer(testConfig(config.Test), http.Dependencies{
		Health:        testHealthCheck(),
		Readiness:     healthusecase.NewServiceReadiness(&fakePinger{}),
		PublicCourses: newTestPublicHandler(t, f),
		Authenticator: newFakeAuthenticator(),
		Courses:       newTestCourseHandler(t, newFakeCoursePorts()),
		PublicLessons: newTestPublicLessonHandler(t),
		Lessons:       newTestLessonHandler(t),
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

func TestPublicCourseRoutesNeedNoDevelopmentFlag(t *testing.T) {
	f := newFakePublicCoursePorts()
	server := newPublicOnlyTestServer(t, f)

	res := send(t, server, nethttp.MethodGet, "/public/courses", "", nil)
	if res.status != nethttp.StatusOK {
		t.Fatalf("list status = %d, want 200 (body %s)", res.status, res.body)
	}

	res = send(t, server, nethttp.MethodGet, "/public/courses/course-1", "", nil)
	if res.status != nethttp.StatusOK {
		t.Fatalf("get status = %d, want 200 (body %s)", res.status, res.body)
	}

	// The development Course routes are still absent.
	res = send(t, server, nethttp.MethodGet, "/courses", "", nil)
	if res.status != nethttp.StatusNotFound {
		t.Fatalf("dev route status = %d, want 404", res.status)
	}
}

func TestPublicCourseListInputAndResponse(t *testing.T) {
	f := newFakePublicCoursePorts()
	server := newPublicOnlyTestServer(t, f)

	res := send(t, server, nethttp.MethodGet, "/public/courses?page=2&pageSize=5", "", nil)
	if res.status != nethttp.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", res.status, res.body)
	}
	want := inbound.ListPublicCoursesInput{Page: 2, PageSize: 5}
	if f.lastOp != "List" || f.lastInput != want {
		t.Fatalf("operation = %q input = %+v, want List %+v", f.lastOp, f.lastInput, want)
	}

	var raw struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(res.body, &raw); err != nil {
		t.Fatalf("decode list body %q: %v", string(res.body), err)
	}
	items, ok := raw.Data["items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("items = %+v, want one item", raw.Data["items"])
	}
	item, ok := items[0].(map[string]any)
	if !ok {
		t.Fatalf("item = %T, want object", items[0])
	}
	if item["id"] != "course-1" || item["chapter_count"] != float64(2) {
		t.Fatalf("item = %+v, want id course-1 and chapter_count 2", item)
	}
	for _, forbidden := range []string{"status", "version"} {
		if _, exists := item[forbidden]; exists {
			t.Fatalf("public item holds %q: %+v", forbidden, item)
		}
	}
}

func TestPublicCourseGetInputAndResponse(t *testing.T) {
	f := newFakePublicCoursePorts()
	server := newPublicOnlyTestServer(t, f)

	res := send(t, server, nethttp.MethodGet, "/public/courses/course-1", "", nil)
	if res.status != nethttp.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", res.status, res.body)
	}
	want := inbound.GetPublicCourseInput{CourseID: "course-1"}
	if f.lastOp != "Get" || f.lastInput != want {
		t.Fatalf("operation = %q input = %+v, want Get %+v", f.lastOp, f.lastInput, want)
	}

	var body struct {
		Data struct {
			ID       string `json:"id"`
			Chapters []struct {
				ID       string `json:"id"`
				Position int    `json:"position"`
			} `json:"chapters"`
		} `json:"data"`
	}
	if err := json.Unmarshal(res.body, &body); err != nil {
		t.Fatalf("decode detail body %q: %v", string(res.body), err)
	}
	if body.Data.ID != "course-1" || len(body.Data.Chapters) != 2 {
		t.Fatalf("detail = %+v, want course-1 with 2 chapters", body.Data)
	}
	if body.Data.Chapters[0].ID != "chapter-1" || body.Data.Chapters[0].Position != 1 {
		t.Fatalf("first chapter = %+v, want chapter-1 at 1", body.Data.Chapters[0])
	}
}

func TestPublicCourseGetMapsNotFound(t *testing.T) {
	f := newFakePublicCoursePorts()
	f.get = func(context.Context, inbound.GetPublicCourseInput) (inbound.PublicCourseDetailView, error) {
		return inbound.PublicCourseDetailView{}, customerrors.NotFound("course_not_found", "course was not found")
	}
	server := newPublicOnlyTestServer(t, f)

	res := send(t, server, nethttp.MethodGet, "/public/courses/draft-course", "", nil)
	if res.status != nethttp.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %s)", res.status, res.body)
	}
	if got := errorBody(t, res.body).Error.Code; got != "course_not_found" {
		t.Fatalf("error code = %q, want course_not_found", got)
	}
}

func TestPublicCourseListRejectsInvalidQuery(t *testing.T) {
	for _, path := range []string{"/public/courses?page=abc", "/public/courses?pageSize=1.5"} {
		f := newFakePublicCoursePorts()
		server := newPublicOnlyTestServer(t, f)

		res := send(t, server, nethttp.MethodGet, path, "", nil)
		if res.status != nethttp.StatusBadRequest {
			t.Fatalf("%s status = %d, want 400", path, res.status)
		}
		if got := errorBody(t, res.body).Error.Code; got != "invalid_query" {
			t.Fatalf("%s error code = %q, want invalid_query", path, got)
		}
		if f.lastOp != "" {
			t.Fatalf("%s called use case %q, want no call", path, f.lastOp)
		}
	}
}

func TestPublicCourseHandlerRequiresEveryUseCase(t *testing.T) {
	cases := []struct {
		name   string
		break_ func(*http.PublicCourseDependencies)
	}{
		{name: "list", break_: func(d *http.PublicCourseDependencies) { d.List = nil }},
		{name: "get", break_: func(d *http.PublicCourseDependencies) { d.Get = nil }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakePublicCoursePorts()
			deps := http.PublicCourseDependencies{List: f, Get: f}
			tc.break_(&deps)
			if _, err := http.NewPublicCourseHandler(deps); err == nil {
				t.Fatalf("expected an error when the %s use case is missing, got nil", tc.name)
			}
		})
	}
}

func TestServerRequiresPublicCourseHandler(t *testing.T) {
	_, err := http.NewServer(testConfig(config.Test), http.Dependencies{
		Health:    testHealthCheck(),
		Readiness: healthusecase.NewServiceReadiness(&fakePinger{}),
		Logger:    testLogger(),
	})
	if err == nil {
		t.Fatal("expected startup to fail when the public course handler is missing")
	}
	if !strings.Contains(err.Error(), "public") {
		t.Fatalf("error = %q, want it to name the missing public course handler", err.Error())
	}
}
