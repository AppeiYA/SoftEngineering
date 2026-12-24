package http_test

import (
	"context"
	"encoding/json"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seplatform/backend/internal/adapters/inbound/http"
	"github.com/seplatform/backend/internal/config"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
	healthusecase "github.com/seplatform/backend/internal/usecases/health"
)

var testTime = time.Date(2026, time.December, 12, 10, 0, 0, 0, time.UTC)

// Test tokens and identities served by fakeAuthenticator. The default token
// is an author who owns the seeded course.
const (
	testAuthorToken      = "author-token"
	testStudentToken     = "student-token"
	testOtherAuthorToken = "other-author-token"
)

var (
	testAuthorIdentity      = inbound.Identity{UserID: "user-1", Roles: []inbound.Role{inbound.RoleStudent, inbound.RoleAuthor}}
	testStudentIdentity     = inbound.Identity{UserID: "user-2", Roles: []inbound.Role{inbound.RoleStudent}}
	testOtherAuthorIdentity = inbound.Identity{UserID: "user-3", Roles: []inbound.Role{inbound.RoleStudent, inbound.RoleAuthor}}
)

// fakeAuthenticator maps a static token to an identity. An unknown token
// returns the same public error as the real authentication use case.
type fakeAuthenticator struct {
	identities map[string]inbound.Identity
}

func newFakeAuthenticator() *fakeAuthenticator {
	return &fakeAuthenticator{identities: map[string]inbound.Identity{
		testAuthorToken:      testAuthorIdentity,
		testStudentToken:     testStudentIdentity,
		testOtherAuthorToken: testOtherAuthorIdentity,
	}}
}

func (a *fakeAuthenticator) Authenticate(_ context.Context, credential string) (inbound.Identity, error) {
	identity, ok := a.identities[credential]
	if !ok {
		return inbound.Identity{}, customerrors.Unauthorized("invalid_token", "the token is not valid")
	}
	return identity, nil
}

func sampleView(version int64) inbound.CourseDetailView {
	return inbound.CourseDetailView{
		ID:        "course-1",
		Title:     "Go Basics",
		Summary:   "An introduction.",
		Status:    "draft",
		Version:   version,
		Chapters:  []inbound.ChapterView{{ID: "chapter-1", Title: "Chapter 1", Position: 1, Status: "draft", CreatedAt: testTime, UpdatedAt: testTime}},
		CreatedAt: testTime,
		UpdatedAt: testTime,
	}
}

type fakeCoursePorts struct {
	lastOp    string
	lastInput any

	create           func(context.Context, inbound.CreateCourseInput) (inbound.CourseDetailView, error)
	list             func(context.Context, inbound.ListCoursesInput) (inbound.CourseList, error)
	get              func(context.Context, inbound.GetCourseInput) (inbound.CourseDetailView, error)
	updateDetails    func(context.Context, inbound.UpdateCourseDetailsInput) (inbound.CourseDetailView, error)
	addChapter       func(context.Context, inbound.AddChapterInput) (inbound.CourseDetailView, error)
	renameChapter    func(context.Context, inbound.RenameChapterInput) (inbound.CourseDetailView, error)
	moveChapter      func(context.Context, inbound.MoveChapterInput) (inbound.CourseDetailView, error)
	removeChapter    func(context.Context, inbound.RemoveChapterInput) (inbound.CourseDetailView, error)
	publishChapter   func(context.Context, inbound.PublishChapterInput) (inbound.CourseDetailView, error)
	unpublishChapter func(context.Context, inbound.UnpublishChapterInput) (inbound.CourseDetailView, error)
	publishCourse    func(context.Context, inbound.PublishCourseInput) (inbound.CourseDetailView, error)
	unpublishCourse  func(context.Context, inbound.UnpublishCourseInput) (inbound.CourseDetailView, error)
}

func newFakeCoursePorts() *fakeCoursePorts {
	f := &fakeCoursePorts{}
	mutation := func() (inbound.CourseDetailView, error) { return sampleView(3), nil }
	f.create = func(context.Context, inbound.CreateCourseInput) (inbound.CourseDetailView, error) {
		return sampleView(1), nil
	}
	f.list = func(context.Context, inbound.ListCoursesInput) (inbound.CourseList, error) {
		return inbound.CourseList{
			Items: []inbound.CourseListItem{{
				ID: "course-1", Title: "Go Basics", Summary: "An introduction.", Status: "draft",
				Version: 1, ChapterCount: 1, CreatedAt: testTime, UpdatedAt: testTime,
			}},
			Total: 1, Page: 1, PageSize: 20,
		}, nil
	}
	f.get = func(context.Context, inbound.GetCourseInput) (inbound.CourseDetailView, error) {
		return sampleView(2), nil
	}
	f.updateDetails = func(context.Context, inbound.UpdateCourseDetailsInput) (inbound.CourseDetailView, error) {
		return mutation()
	}
	f.addChapter = func(context.Context, inbound.AddChapterInput) (inbound.CourseDetailView, error) {
		return mutation()
	}
	f.renameChapter = func(context.Context, inbound.RenameChapterInput) (inbound.CourseDetailView, error) {
		return mutation()
	}
	f.moveChapter = func(context.Context, inbound.MoveChapterInput) (inbound.CourseDetailView, error) {
		return mutation()
	}
	f.removeChapter = func(context.Context, inbound.RemoveChapterInput) (inbound.CourseDetailView, error) {
		return mutation()
	}
	f.publishChapter = func(context.Context, inbound.PublishChapterInput) (inbound.CourseDetailView, error) {
		return mutation()
	}
	f.unpublishChapter = func(context.Context, inbound.UnpublishChapterInput) (inbound.CourseDetailView, error) {
		return mutation()
	}
	f.publishCourse = func(context.Context, inbound.PublishCourseInput) (inbound.CourseDetailView, error) {
		return mutation()
	}
	f.unpublishCourse = func(context.Context, inbound.UnpublishCourseInput) (inbound.CourseDetailView, error) {
		return mutation()
	}
	return f
}

func (f *fakeCoursePorts) Create(ctx context.Context, in inbound.CreateCourseInput) (inbound.CourseDetailView, error) {
	f.lastOp, f.lastInput = "Create", in
	return f.create(ctx, in)
}

func (f *fakeCoursePorts) List(ctx context.Context, in inbound.ListCoursesInput) (inbound.CourseList, error) {
	f.lastOp, f.lastInput = "List", in
	return f.list(ctx, in)
}

func (f *fakeCoursePorts) Get(ctx context.Context, in inbound.GetCourseInput) (inbound.CourseDetailView, error) {
	f.lastOp, f.lastInput = "Get", in
	return f.get(ctx, in)
}

func (f *fakeCoursePorts) UpdateDetails(ctx context.Context, in inbound.UpdateCourseDetailsInput) (inbound.CourseDetailView, error) {
	f.lastOp, f.lastInput = "UpdateDetails", in
	return f.updateDetails(ctx, in)
}

func (f *fakeCoursePorts) AddChapter(ctx context.Context, in inbound.AddChapterInput) (inbound.CourseDetailView, error) {
	f.lastOp, f.lastInput = "AddChapter", in
	return f.addChapter(ctx, in)
}

func (f *fakeCoursePorts) RenameChapter(ctx context.Context, in inbound.RenameChapterInput) (inbound.CourseDetailView, error) {
	f.lastOp, f.lastInput = "RenameChapter", in
	return f.renameChapter(ctx, in)
}

func (f *fakeCoursePorts) MoveChapter(ctx context.Context, in inbound.MoveChapterInput) (inbound.CourseDetailView, error) {
	f.lastOp, f.lastInput = "MoveChapter", in
	return f.moveChapter(ctx, in)
}

func (f *fakeCoursePorts) RemoveChapter(ctx context.Context, in inbound.RemoveChapterInput) (inbound.CourseDetailView, error) {
	f.lastOp, f.lastInput = "RemoveChapter", in
	return f.removeChapter(ctx, in)
}

func (f *fakeCoursePorts) PublishChapter(ctx context.Context, in inbound.PublishChapterInput) (inbound.CourseDetailView, error) {
	f.lastOp, f.lastInput = "PublishChapter", in
	return f.publishChapter(ctx, in)
}

func (f *fakeCoursePorts) UnpublishChapter(ctx context.Context, in inbound.UnpublishChapterInput) (inbound.CourseDetailView, error) {
	f.lastOp, f.lastInput = "UnpublishChapter", in
	return f.unpublishChapter(ctx, in)
}

func (f *fakeCoursePorts) Publish(ctx context.Context, in inbound.PublishCourseInput) (inbound.CourseDetailView, error) {
	f.lastOp, f.lastInput = "PublishCourse", in
	return f.publishCourse(ctx, in)
}

func (f *fakeCoursePorts) Unpublish(ctx context.Context, in inbound.UnpublishCourseInput) (inbound.CourseDetailView, error) {
	f.lastOp, f.lastInput = "UnpublishCourse", in
	return f.unpublishCourse(ctx, in)
}

func newTestCourseHandler(t *testing.T, f *fakeCoursePorts) *http.CourseHandler {
	t.Helper()

	handler, err := http.NewCourseHandler(http.CourseDependencies{
		Create:           f,
		List:             f,
		Get:              f,
		UpdateDetails:    f,
		AddChapter:       f,
		RenameChapter:    f,
		MoveChapter:      f,
		RemoveChapter:    f,
		PublishChapter:   f,
		UnpublishChapter: f,
		PublishCourse:    f,
		UnpublishCourse:  f,
	})
	if err != nil {
		t.Fatalf("build course handler: %v", err)
	}
	return handler
}

func newCourseTestServer(t *testing.T, f *fakeCoursePorts, env config.Environment) *http.Server {
	t.Helper()

	deps := http.Dependencies{
		Health:        testHealthCheck(),
		Readiness:     healthusecase.NewServiceReadiness(&fakePinger{}),
		PublicCourses: newTestPublicHandler(t, newFakePublicCoursePorts()),
		Authenticator: newFakeAuthenticator(),
		Courses:       newTestCourseHandler(t, f),
		PublicLessons: newTestPublicLessonHandler(t),
		Lessons:       newTestLessonHandler(t),
		Sources:       newTestSourceHandler(t),
		Extractions:   newTestExtractionHandler(t),
		Analyses:      newTestAnalysisHandler(t),
		Logger:        testLogger(),
	}

	server, err := http.NewServer(testConfig(env), deps)
	if err != nil {
		t.Fatalf("build server: %v", err)
	}
	return server
}

type responseResult struct {
	status int
	header nethttp.Header
	body   []byte
}

// send sends a request with the default author token. A test that needs
// another caller uses sendAs; a test that needs no token calls sendAs with an
// empty token.
func send(t *testing.T, server *http.Server, method, path, body string, headers map[string]string) responseResult {
	t.Helper()
	return sendAs(t, server, testAuthorToken, method, path, body, headers)
}

func sendAs(t *testing.T, server *http.Server, token, method, path, body string, headers map[string]string) responseResult {
	t.Helper()

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	if token != "" {
		if _, set := headers["Authorization"]; !set {
			req.Header.Set("Authorization", "Bearer "+token)
		}
	}

	resp, err := server.App().Test(req)
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer resp.Body.Close()

	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return responseResult{status: resp.StatusCode, header: resp.Header, body: payload}
}

type apiErrorEnvelope struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func errorBody(t *testing.T, body []byte) apiErrorEnvelope {
	t.Helper()

	var env apiErrorEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("decode error body %q: %v", string(body), err)
	}
	return env
}

type detailEnvelope struct {
	Data struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		Summary  string `json:"summary"`
		Status   string `json:"status"`
		Version  int64  `json:"version"`
		Chapters []struct {
			ID       string `json:"id"`
			Title    string `json:"title"`
			Position int    `json:"position"`
			Status   string `json:"status"`
		} `json:"chapters"`
		CreatedAt time.Time `json:"created_at"`
		UpdatedAt time.Time `json:"updated_at"`
	} `json:"data"`
}

type listEnvelope struct {
	Data struct {
		Items []struct {
			ID           string `json:"id"`
			Version      int64  `json:"version"`
			ChapterCount int    `json:"chapter_count"`
			Status       string `json:"status"`
		} `json:"items"`
		Total    int `json:"total"`
		Page     int `json:"page"`
		PageSize int `json:"page_size"`
	} `json:"data"`
}

type routeCase struct {
	name        string
	method      string
	path        string
	body        string
	headers     map[string]string
	wantStatus  int
	wantETag    string
	wantVersion int64
	wantOp      string
}

func ifMatch(value string) map[string]string {
	return map[string]string{"If-Match": value}
}

func allRouteCases() []routeCase {
	match := ifMatch(`"course-2"`)
	return []routeCase{
		{name: "create course", method: nethttp.MethodPost, path: "/me/courses", body: `{"title":"Go Basics","summary":"An introduction."}`, wantStatus: nethttp.StatusCreated, wantETag: `"course-1"`, wantVersion: 1, wantOp: "Create"},
		{name: "list courses", method: nethttp.MethodGet, path: "/me/courses?page=2&pageSize=5", wantStatus: nethttp.StatusOK, wantOp: "List"},
		{name: "get course", method: nethttp.MethodGet, path: "/me/courses/course-1", wantStatus: nethttp.StatusOK, wantETag: `"course-2"`, wantVersion: 2, wantOp: "Get"},
		{name: "update details", method: nethttp.MethodPatch, path: "/me/courses/course-1", body: `{"title":"New title"}`, headers: match, wantStatus: nethttp.StatusOK, wantETag: `"course-3"`, wantVersion: 3, wantOp: "UpdateDetails"},
		{name: "add chapter", method: nethttp.MethodPost, path: "/me/courses/course-1/chapters", body: `{"title":"New chapter"}`, headers: match, wantStatus: nethttp.StatusCreated, wantETag: `"course-3"`, wantVersion: 3, wantOp: "AddChapter"},
		{name: "rename chapter", method: nethttp.MethodPatch, path: "/me/courses/course-1/chapters/chapter-1", body: `{"title":"Renamed"}`, headers: match, wantStatus: nethttp.StatusOK, wantETag: `"course-3"`, wantVersion: 3, wantOp: "RenameChapter"},
		{name: "move chapter", method: nethttp.MethodPost, path: "/me/courses/course-1/chapters/chapter-1/move", body: `{"position":2}`, headers: match, wantStatus: nethttp.StatusOK, wantETag: `"course-3"`, wantVersion: 3, wantOp: "MoveChapter"},
		{name: "remove chapter", method: nethttp.MethodDelete, path: "/me/courses/course-1/chapters/chapter-1", headers: match, wantStatus: nethttp.StatusOK, wantETag: `"course-3"`, wantVersion: 3, wantOp: "RemoveChapter"},
		{name: "publish chapter", method: nethttp.MethodPost, path: "/me/courses/course-1/chapters/chapter-1/publish", headers: match, wantStatus: nethttp.StatusOK, wantETag: `"course-3"`, wantVersion: 3, wantOp: "PublishChapter"},
		{name: "unpublish chapter", method: nethttp.MethodPost, path: "/me/courses/course-1/chapters/chapter-1/unpublish", headers: match, wantStatus: nethttp.StatusOK, wantETag: `"course-3"`, wantVersion: 3, wantOp: "UnpublishChapter"},
		{name: "publish course", method: nethttp.MethodPost, path: "/me/courses/course-1/publish", headers: match, wantStatus: nethttp.StatusOK, wantETag: `"course-3"`, wantVersion: 3, wantOp: "PublishCourse"},
		{name: "unpublish course", method: nethttp.MethodPost, path: "/me/courses/course-1/unpublish", headers: match, wantStatus: nethttp.StatusOK, wantETag: `"course-3"`, wantVersion: 3, wantOp: "UnpublishCourse"},
	}
}

// TestDevelopmentCourseRouteSetIsComplete sends a valid request to each of
// the 12 Course routes and checks the status, ETag, version and operation.
// A missing route would return 404 and fail the test.
func TestDevelopmentCourseRouteSetIsComplete(t *testing.T) {
	for _, tc := range allRouteCases() {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeCoursePorts()
			server := newCourseTestServer(t, f, config.Development)

			res := send(t, server, tc.method, tc.path, tc.body, tc.headers)

			if res.status != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body %s)", res.status, tc.wantStatus, res.body)
			}
			if f.lastOp != tc.wantOp {
				t.Fatalf("operation = %q, want %q", f.lastOp, tc.wantOp)
			}
			if got := res.header.Get("ETag"); got != tc.wantETag {
				t.Fatalf("ETag = %q, want %q", got, tc.wantETag)
			}

			if tc.wantOp == "List" {
				var env listEnvelope
				if err := json.Unmarshal(res.body, &env); err != nil {
					t.Fatalf("decode list body %q: %v", string(res.body), err)
				}
				if len(env.Data.Items) != 1 || env.Data.Items[0].Version != 1 || env.Data.Items[0].ChapterCount != 1 {
					t.Fatalf("list body = %+v, want one item at version 1", env.Data)
				}
				return
			}

			var env detailEnvelope
			if err := json.Unmarshal(res.body, &env); err != nil {
				t.Fatalf("decode detail body %q: %v", string(res.body), err)
			}
			if env.Data.Version != tc.wantVersion {
				t.Fatalf("version = %d, want %d", env.Data.Version, tc.wantVersion)
			}
			if env.Data.ID != "course-1" {
				t.Fatalf("id = %q, want course-1", env.Data.ID)
			}
		})
	}
}

func TestCreateCourseHandlerInput(t *testing.T) {
	f := newFakeCoursePorts()
	server := newCourseTestServer(t, f, config.Development)

	res := send(t, server, nethttp.MethodPost, "/me/courses", `{"title":"Go Basics","summary":"An introduction."}`, nil)
	if res.status != nethttp.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %s)", res.status, res.body)
	}
	want := inbound.CreateCourseInput{Actor: testAuthorIdentity, Title: "Go Basics", Summary: "An introduction."}
	if !reflect.DeepEqual(f.lastInput, want) {
		t.Fatalf("input = %+v, want %+v", f.lastInput, want)
	}
}

func TestListCoursesHandlerInputAndResponse(t *testing.T) {
	f := newFakeCoursePorts()
	server := newCourseTestServer(t, f, config.Development)

	res := send(t, server, nethttp.MethodGet, "/me/courses?page=2&pageSize=5", "", nil)
	if res.status != nethttp.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", res.status, res.body)
	}
	want := inbound.ListCoursesInput{Actor: testAuthorIdentity, Page: 2, PageSize: 5}
	if !reflect.DeepEqual(f.lastInput, want) {
		t.Fatalf("input = %+v, want %+v", f.lastInput, want)
	}

	var env listEnvelope
	if err := json.Unmarshal(res.body, &env); err != nil {
		t.Fatalf("decode list body %q: %v", string(res.body), err)
	}
	if env.Data.Total != 1 || env.Data.Page != 1 || env.Data.PageSize != 20 {
		t.Fatalf("list page = %+v, want total 1 page 1 size 20 from the use case", env.Data)
	}
	if len(env.Data.Items) != 1 || env.Data.Items[0].Version != 1 {
		t.Fatalf("items = %+v, want one item at version 1", env.Data.Items)
	}
}

func TestListCoursesRejectsNonIntegerQuery(t *testing.T) {
	for _, path := range []string{"/me/courses?page=abc", "/me/courses?pageSize=1.5"} {
		f := newFakeCoursePorts()
		server := newCourseTestServer(t, f, config.Development)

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

type mutationCase struct {
	name       string
	method     string
	path       string
	body       string
	wantStatus int
	wantOp     string
	check      func(t *testing.T, in any)
}

func checkExpectedVersion(t *testing.T, got, want int64) {
	t.Helper()
	if got != want {
		t.Fatalf("expected version = %d, want %d", got, want)
	}
}

func mutationCases() []mutationCase {
	return []mutationCase{
		{
			name: "update details", method: nethttp.MethodPatch, path: "/me/courses/course-1",
			body: `{"title":"New title","summary":"New summary"}`, wantStatus: nethttp.StatusOK, wantOp: "UpdateDetails",
			check: func(t *testing.T, in any) {
				v, ok := in.(inbound.UpdateCourseDetailsInput)
				if !ok {
					t.Fatalf("input type = %T, want UpdateCourseDetailsInput", in)
				}
				if v.CourseID != "course-1" {
					t.Fatalf("course id = %q, want course-1", v.CourseID)
				}
				if v.Title == nil || *v.Title != "New title" || v.Summary == nil || *v.Summary != "New summary" {
					t.Fatalf("title/summary = %v/%v, want New title/New summary", v.Title, v.Summary)
				}
				checkExpectedVersion(t, v.ExpectedVersion, 2)
			},
		},
		{
			name: "add chapter", method: nethttp.MethodPost, path: "/me/courses/course-1/chapters",
			body: `{"title":"New chapter"}`, wantStatus: nethttp.StatusCreated, wantOp: "AddChapter",
			check: func(t *testing.T, in any) {
				v, ok := in.(inbound.AddChapterInput)
				if !ok {
					t.Fatalf("input type = %T, want AddChapterInput", in)
				}
				if v.CourseID != "course-1" || v.Title != "New chapter" {
					t.Fatalf("input = %+v, want course-1 / New chapter", v)
				}
				checkExpectedVersion(t, v.ExpectedVersion, 2)
			},
		},
		{
			name: "rename chapter", method: nethttp.MethodPatch, path: "/me/courses/course-1/chapters/chapter-1",
			body: `{"title":"Renamed"}`, wantStatus: nethttp.StatusOK, wantOp: "RenameChapter",
			check: func(t *testing.T, in any) {
				v, ok := in.(inbound.RenameChapterInput)
				if !ok {
					t.Fatalf("input type = %T, want RenameChapterInput", in)
				}
				if v.CourseID != "course-1" || v.ChapterID != "chapter-1" || v.Title != "Renamed" {
					t.Fatalf("input = %+v, want course-1 / chapter-1 / Renamed", v)
				}
				checkExpectedVersion(t, v.ExpectedVersion, 2)
			},
		},
		{
			name: "move chapter", method: nethttp.MethodPost, path: "/me/courses/course-1/chapters/chapter-1/move",
			body: `{"position":2}`, wantStatus: nethttp.StatusOK, wantOp: "MoveChapter",
			check: func(t *testing.T, in any) {
				v, ok := in.(inbound.MoveChapterInput)
				if !ok {
					t.Fatalf("input type = %T, want MoveChapterInput", in)
				}
				if v.CourseID != "course-1" || v.ChapterID != "chapter-1" || v.Position != 2 {
					t.Fatalf("input = %+v, want course-1 / chapter-1 at 2", v)
				}
				checkExpectedVersion(t, v.ExpectedVersion, 2)
			},
		},
		{
			name: "remove chapter", method: nethttp.MethodDelete, path: "/me/courses/course-1/chapters/chapter-1",
			wantStatus: nethttp.StatusOK, wantOp: "RemoveChapter",
			check: func(t *testing.T, in any) {
				v, ok := in.(inbound.RemoveChapterInput)
				if !ok {
					t.Fatalf("input type = %T, want RemoveChapterInput", in)
				}
				if v.CourseID != "course-1" || v.ChapterID != "chapter-1" {
					t.Fatalf("input = %+v, want course-1 / chapter-1", v)
				}
				checkExpectedVersion(t, v.ExpectedVersion, 2)
			},
		},
		{
			name: "publish chapter", method: nethttp.MethodPost, path: "/me/courses/course-1/chapters/chapter-1/publish",
			wantStatus: nethttp.StatusOK, wantOp: "PublishChapter",
			check: func(t *testing.T, in any) {
				v, ok := in.(inbound.PublishChapterInput)
				if !ok {
					t.Fatalf("input type = %T, want PublishChapterInput", in)
				}
				if v.CourseID != "course-1" || v.ChapterID != "chapter-1" {
					t.Fatalf("input = %+v, want course-1 / chapter-1", v)
				}
				checkExpectedVersion(t, v.ExpectedVersion, 2)
			},
		},
		{
			name: "unpublish chapter", method: nethttp.MethodPost, path: "/me/courses/course-1/chapters/chapter-1/unpublish",
			wantStatus: nethttp.StatusOK, wantOp: "UnpublishChapter",
			check: func(t *testing.T, in any) {
				v, ok := in.(inbound.UnpublishChapterInput)
				if !ok {
					t.Fatalf("input type = %T, want UnpublishChapterInput", in)
				}
				if v.CourseID != "course-1" || v.ChapterID != "chapter-1" {
					t.Fatalf("input = %+v, want course-1 / chapter-1", v)
				}
				checkExpectedVersion(t, v.ExpectedVersion, 2)
			},
		},
		{
			name: "publish course", method: nethttp.MethodPost, path: "/me/courses/course-1/publish",
			wantStatus: nethttp.StatusOK, wantOp: "PublishCourse",
			check: func(t *testing.T, in any) {
				v, ok := in.(inbound.PublishCourseInput)
				if !ok {
					t.Fatalf("input type = %T, want PublishCourseInput", in)
				}
				if v.CourseID != "course-1" {
					t.Fatalf("course id = %q, want course-1", v.CourseID)
				}
				checkExpectedVersion(t, v.ExpectedVersion, 2)
			},
		},
		{
			name: "unpublish course", method: nethttp.MethodPost, path: "/me/courses/course-1/unpublish",
			wantStatus: nethttp.StatusOK, wantOp: "UnpublishCourse",
			check: func(t *testing.T, in any) {
				v, ok := in.(inbound.UnpublishCourseInput)
				if !ok {
					t.Fatalf("input type = %T, want UnpublishCourseInput", in)
				}
				if v.CourseID != "course-1" {
					t.Fatalf("course id = %q, want course-1", v.CourseID)
				}
				checkExpectedVersion(t, v.ExpectedVersion, 2)
			},
		},
	}
}

func TestMutationHandlersPassIfMatchVersionAndInput(t *testing.T) {
	for _, tc := range mutationCases() {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeCoursePorts()
			server := newCourseTestServer(t, f, config.Development)

			res := send(t, server, tc.method, tc.path, tc.body, ifMatch(`"course-2"`))

			if res.status != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body %s)", res.status, tc.wantStatus, res.body)
			}
			if f.lastOp != tc.wantOp {
				t.Fatalf("operation = %q, want %q", f.lastOp, tc.wantOp)
			}
			tc.check(t, f.lastInput)
			if got := res.header.Get("ETag"); got != `"course-3"` {
				t.Fatalf("ETag = %q, want %q", got, `"course-3"`)
			}
		})
	}
}

func TestMutationsRequireExpectedVersion(t *testing.T) {
	for _, tc := range mutationCases() {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeCoursePorts()
			server := newCourseTestServer(t, f, config.Development)

			res := send(t, server, tc.method, tc.path, tc.body, nil)

			if res.status != nethttp.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (body %s)", res.status, res.body)
			}
			if got := errorBody(t, res.body).Error.Code; got != "version_required" {
				t.Fatalf("error code = %q, want version_required", got)
			}
			if f.lastOp != "" {
				t.Fatalf("use case %q was called, want no call", f.lastOp)
			}
		})
	}
}

func TestMutationBodyExpectedVersion(t *testing.T) {
	f := newFakeCoursePorts()
	server := newCourseTestServer(t, f, config.Development)

	res := send(t, server, nethttp.MethodPatch, "/me/courses/course-1", `{"title":"New title","expectedVersion":2}`, nil)
	if res.status != nethttp.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", res.status, res.body)
	}
	v, ok := f.lastInput.(inbound.UpdateCourseDetailsInput)
	if !ok {
		t.Fatalf("input type = %T, want UpdateCourseDetailsInput", f.lastInput)
	}
	checkExpectedVersion(t, v.ExpectedVersion, 2)
}

func TestMutationAcceptsMatchingIfMatchAndBody(t *testing.T) {
	f := newFakeCoursePorts()
	server := newCourseTestServer(t, f, config.Development)

	res := send(t, server, nethttp.MethodPatch, "/me/courses/course-1", `{"title":"New title","expectedVersion":2}`, ifMatch(`"course-2"`))
	if res.status != nethttp.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", res.status, res.body)
	}
}

func TestMutationRejectsMismatchedIfMatchAndBody(t *testing.T) {
	f := newFakeCoursePorts()
	server := newCourseTestServer(t, f, config.Development)

	res := send(t, server, nethttp.MethodPatch, "/me/courses/course-1", `{"title":"New title","expectedVersion":1}`, ifMatch(`"course-2"`))
	if res.status != nethttp.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %s)", res.status, res.body)
	}
	if got := errorBody(t, res.body).Error.Code; got != "version_mismatch" {
		t.Fatalf("error code = %q, want version_mismatch", got)
	}
	if f.lastOp != "" {
		t.Fatalf("use case %q was called, want no call", f.lastOp)
	}
}

func TestMutationRejectsInvalidVersionValues(t *testing.T) {
	cases := []struct {
		name    string
		header  string
		body    string
		wantErr string
	}{
		{name: "unquoted if-match", header: "course-2", body: `{"title":"New"}`, wantErr: "version_invalid"},
		{name: "wrong etag prefix", header: `"lesson-2"`, body: `{"title":"New"}`, wantErr: "version_invalid"},
		{name: "zero version in etag", header: `"course-0"`, body: `{"title":"New"}`, wantErr: "version_invalid"},
		{name: "non numeric version in etag", header: `"course-x"`, body: `{"title":"New"}`, wantErr: "version_invalid"},
		{name: "weak etag", header: `W/"course-2"`, body: `{"title":"New"}`, wantErr: "version_invalid"},
		{name: "zero body version", body: `{"title":"New","expectedVersion":0}`, wantErr: "version_invalid"},
		{name: "negative body version", body: `{"title":"New","expectedVersion":-1}`, wantErr: "version_invalid"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeCoursePorts()
			server := newCourseTestServer(t, f, config.Development)

			var headers map[string]string
			if tc.header != "" {
				headers = ifMatch(tc.header)
			}
			res := send(t, server, nethttp.MethodPatch, "/me/courses/course-1", tc.body, headers)

			if res.status != nethttp.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (body %s)", res.status, res.body)
			}
			if got := errorBody(t, res.body).Error.Code; got != tc.wantErr {
				t.Fatalf("error code = %q, want %q", got, tc.wantErr)
			}
			if f.lastOp != "" {
				t.Fatalf("use case %q was called, want no call", f.lastOp)
			}
		})
	}
}

func TestInvalidRequestBodiesAreRejected(t *testing.T) {
	cases := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{name: "empty body", method: nethttp.MethodPost, path: "/me/courses", body: ""},
		{name: "blank body", method: nethttp.MethodPost, path: "/me/courses", body: "   "},
		{name: "broken json", method: nethttp.MethodPost, path: "/me/courses", body: `{"title":`},
		{name: "unknown field", method: nethttp.MethodPost, path: "/me/courses", body: `{"title":"Go","bogus":1}`},
		{name: "trailing data", method: nethttp.MethodPost, path: "/me/courses", body: `{"title":"Go"}{"title":"X"}`},
		{name: "wrong type", method: nethttp.MethodPost, path: "/me/courses", body: `{"title":123}`},
		{name: "wrong expected version type", method: nethttp.MethodPatch, path: "/me/courses/course-1", body: `{"title":"New","expectedVersion":"two"}`},
		{name: "array instead of object", method: nethttp.MethodPost, path: "/me/courses", body: `[]`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeCoursePorts()
			server := newCourseTestServer(t, f, config.Development)

			headers := ifMatch(`"course-2"`)
			res := send(t, server, tc.method, tc.path, tc.body, headers)

			if res.status != nethttp.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (body %s)", res.status, res.body)
			}
			if got := errorBody(t, res.body).Error.Code; got != "invalid_body" {
				t.Fatalf("error code = %q, want invalid_body", got)
			}
			if f.lastOp != "" {
				t.Fatalf("use case %q was called, want no call", f.lastOp)
			}
		})
	}
}

func TestErrorKindsMapToStatuses(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
		wantMsg    string
	}{
		{name: "invalid", err: customerrors.Invalid("bad_input", "the input is bad"), wantStatus: nethttp.StatusBadRequest, wantCode: "bad_input", wantMsg: "the input is bad"},
		{name: "unauthorized", err: customerrors.Unauthorized("invalid_token", "the token is not valid"), wantStatus: nethttp.StatusUnauthorized, wantCode: "invalid_token", wantMsg: "the token is not valid"},
		{name: "forbidden", err: customerrors.Forbidden("author_role_required", "the author role is required"), wantStatus: nethttp.StatusForbidden, wantCode: "author_role_required", wantMsg: "the author role is required"},
		{name: "not found", err: customerrors.NotFound("course_not_found", "course was not found"), wantStatus: nethttp.StatusNotFound, wantCode: "course_not_found", wantMsg: "course was not found"},
		{name: "conflict", err: customerrors.Conflict("course_conflict", "course changed"), wantStatus: nethttp.StatusConflict, wantCode: "course_conflict", wantMsg: "course changed"},
		{name: "unavailable", err: customerrors.Unavailable("not_ready", "service is not ready"), wantStatus: nethttp.StatusServiceUnavailable, wantCode: "not_ready", wantMsg: "service is not ready"},
		{name: "internal", err: customerrors.Internal("boom", "secret detail"), wantStatus: nethttp.StatusInternalServerError, wantCode: "boom", wantMsg: "internal server error"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeCoursePorts()
			f.get = func(context.Context, inbound.GetCourseInput) (inbound.CourseDetailView, error) {
				return inbound.CourseDetailView{}, tc.err
			}
			server := newCourseTestServer(t, f, config.Development)

			res := send(t, server, nethttp.MethodGet, "/me/courses/course-1", "", nil)
			if res.status != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body %s)", res.status, tc.wantStatus, res.body)
			}
			env := errorBody(t, res.body)
			if env.Error.Code != tc.wantCode {
				t.Fatalf("error code = %q, want %q", env.Error.Code, tc.wantCode)
			}
			if env.Error.Message != tc.wantMsg {
				t.Fatalf("error message = %q, want %q", env.Error.Message, tc.wantMsg)
			}
		})
	}
}

func TestRemoveChapterReturnsChapterHasLessonsConflict(t *testing.T) {
	f := newFakeCoursePorts()
	f.removeChapter = func(context.Context, inbound.RemoveChapterInput) (inbound.CourseDetailView, error) {
		return inbound.CourseDetailView{}, customerrors.Conflict("chapter_has_lessons", "chapter still has lessons and cannot be removed")
	}
	server := newCourseTestServer(t, f, config.Development)

	res := send(t, server, nethttp.MethodDelete, "/me/courses/course-1/chapters/chapter-1", "", ifMatch(`"course-2"`))
	if res.status != nethttp.StatusConflict {
		t.Fatalf("status = %d, want 409 (body %s)", res.status, res.body)
	}
	if got := errorBody(t, res.body).Error.Code; got != "chapter_has_lessons" {
		t.Fatalf("error code = %q, want chapter_has_lessons", got)
	}
}

func TestStartupFailsWithoutAuthentication(t *testing.T) {
	handler := newTestCourseHandler(t, newFakeCoursePorts())

	for _, env := range []config.Environment{config.Development, config.Test, config.Production} {
		t.Run(string(env), func(t *testing.T) {
			server, err := http.NewServer(testConfig(env), http.Dependencies{
				Health:        testHealthCheck(),
				Readiness:     healthusecase.NewServiceReadiness(&fakePinger{}),
				PublicCourses: newTestPublicHandler(t, newFakePublicCoursePorts()),
				Courses:       handler,
				PublicLessons: newTestPublicLessonHandler(t),
				Lessons:       newTestLessonHandler(t),
				Sources:       newTestSourceHandler(t),
				Extractions:   newTestExtractionHandler(t),
				Analyses:      newTestAnalysisHandler(t),
				Logger:        testLogger(),
			})
			if err == nil {
				t.Fatal("expected startup to fail without an authentication adapter, got nil")
			}
			if server != nil {
				t.Fatal("expected no server when startup fails")
			}
			message := err.Error()
			if !strings.Contains(message, "authentication") {
				t.Fatalf("error = %q, want it to name the missing authentication configuration", message)
			}
			if !strings.Contains(message, "POST /me/courses") {
				t.Fatalf("error = %q, want it to name the protected routes", message)
			}
		})
	}
}

func TestStartupFailsWithoutCourseUseCases(t *testing.T) {
	for _, env := range []config.Environment{config.Development, config.Test, config.Production} {
		t.Run(string(env), func(t *testing.T) {
			_, err := http.NewServer(testConfig(env), http.Dependencies{
				Health:        testHealthCheck(),
				Readiness:     healthusecase.NewServiceReadiness(&fakePinger{}),
				PublicCourses: newTestPublicHandler(t, newFakePublicCoursePorts()),
				Authenticator: newFakeAuthenticator(),
				Logger:        testLogger(),
			})
			if err == nil {
				t.Fatal("expected startup to fail when the course use cases are missing")
			}
			if !strings.Contains(err.Error(), "course") {
				t.Fatalf("error = %q, want it to name the missing course use cases", err.Error())
			}
		})
	}
}

// TestProductionStartsWithAuthenticatedAuthorRoutes proves that production
// now starts with the real route set, and that the old unauthenticated
// /courses paths are gone.
func TestProductionStartsWithAuthenticatedAuthorRoutes(t *testing.T) {
	f := newFakeCoursePorts()
	server := newCourseTestServer(t, f, config.Production)

	res := send(t, server, nethttp.MethodGet, "/me/courses", "", nil)
	if res.status != nethttp.StatusOK {
		t.Fatalf("authenticated author list status = %d, want 200 (body %s)", res.status, res.body)
	}

	res = sendAs(t, server, "", nethttp.MethodGet, "/me/courses", "", nil)
	if res.status != nethttp.StatusUnauthorized {
		t.Fatalf("unauthenticated author list status = %d, want 401 (body %s)", res.status, res.body)
	}

	res = send(t, server, nethttp.MethodGet, "/courses", "", nil)
	if res.status != nethttp.StatusNotFound {
		t.Fatalf("old open /courses route status = %d, want 404 (body %s)", res.status, res.body)
	}
}

func TestAuthorRoutesRequireAuthentication(t *testing.T) {
	cases := []struct {
		name       string
		path       string
		wantStatus int
		wantCode   string
	}{
		{name: "missing header", path: "/me/courses", wantStatus: nethttp.StatusUnauthorized, wantCode: "authentication_required"},
		{name: "wrong scheme", path: "/me/courses", wantStatus: nethttp.StatusUnauthorized, wantCode: "authentication_required"},
		{name: "empty token", path: "/me/courses", wantStatus: nethttp.StatusUnauthorized, wantCode: "authentication_required"},
		{name: "unknown token", path: "/me/courses", wantStatus: nethttp.StatusUnauthorized, wantCode: "invalid_token"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeCoursePorts()
			server := newCourseTestServer(t, f, config.Production)

			var res responseResult
			switch tc.name {
			case "missing header":
				res = sendAs(t, server, "", nethttp.MethodGet, tc.path, "", nil)
			case "wrong scheme":
				res = sendAs(t, server, "", nethttp.MethodGet, tc.path, "", map[string]string{"Authorization": "Basic abc"})
			case "empty token":
				res = sendAs(t, server, "", nethttp.MethodGet, tc.path, "", map[string]string{"Authorization": "Bearer "})
			case "unknown token":
				res = sendAs(t, server, "wrong-token", nethttp.MethodGet, tc.path, "", nil)
			}

			if res.status != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body %s)", res.status, tc.wantStatus, res.body)
			}
			if got := errorBody(t, res.body).Error.Code; got != tc.wantCode {
				t.Fatalf("error code = %q, want %q", got, tc.wantCode)
			}
			if f.lastOp != "" {
				t.Fatalf("use case %q was called without a verified identity, want no call", f.lastOp)
			}
		})
	}
}

func TestAuthorRoutesPassStudentRoleToUseCase(t *testing.T) {
	f := newFakeCoursePorts()
	f.list = func(context.Context, inbound.ListCoursesInput) (inbound.CourseList, error) {
		return inbound.CourseList{}, customerrors.Forbidden("author_role_required", "the author role is required")
	}
	server := newCourseTestServer(t, f, config.Production)

	res := sendAs(t, server, testStudentToken, nethttp.MethodGet, "/me/courses", "", nil)
	if res.status != nethttp.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %s)", res.status, res.body)
	}
	if got := errorBody(t, res.body).Error.Code; got != "author_role_required" {
		t.Fatalf("error code = %q, want author_role_required", got)
	}
	in, ok := f.lastInput.(inbound.ListCoursesInput)
	if !ok {
		t.Fatalf("input type = %T, want ListCoursesInput", f.lastInput)
	}
	if !reflect.DeepEqual(in.Actor, testStudentIdentity) {
		t.Fatalf("actor = %+v, want the verified student identity", in.Actor)
	}
}

func TestCourseHandlerRequiresEveryUseCase(t *testing.T) {
	full := func() http.CourseDependencies {
		f := newFakeCoursePorts()
		return http.CourseDependencies{
			Create:           f,
			List:             f,
			Get:              f,
			UpdateDetails:    f,
			AddChapter:       f,
			RenameChapter:    f,
			MoveChapter:      f,
			RemoveChapter:    f,
			PublishChapter:   f,
			UnpublishChapter: f,
			PublishCourse:    f,
			UnpublishCourse:  f,
		}
	}

	cases := []struct {
		name   string
		break_ func(*http.CourseDependencies)
	}{
		{name: "create", break_: func(d *http.CourseDependencies) { d.Create = nil }},
		{name: "list", break_: func(d *http.CourseDependencies) { d.List = nil }},
		{name: "get", break_: func(d *http.CourseDependencies) { d.Get = nil }},
		{name: "update details", break_: func(d *http.CourseDependencies) { d.UpdateDetails = nil }},
		{name: "add chapter", break_: func(d *http.CourseDependencies) { d.AddChapter = nil }},
		{name: "rename chapter", break_: func(d *http.CourseDependencies) { d.RenameChapter = nil }},
		{name: "move chapter", break_: func(d *http.CourseDependencies) { d.MoveChapter = nil }},
		{name: "remove chapter", break_: func(d *http.CourseDependencies) { d.RemoveChapter = nil }},
		{name: "publish chapter", break_: func(d *http.CourseDependencies) { d.PublishChapter = nil }},
		{name: "unpublish chapter", break_: func(d *http.CourseDependencies) { d.UnpublishChapter = nil }},
		{name: "publish course", break_: func(d *http.CourseDependencies) { d.PublishCourse = nil }},
		{name: "unpublish course", break_: func(d *http.CourseDependencies) { d.UnpublishCourse = nil }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			deps := full()
			tc.break_(&deps)
			if _, err := http.NewCourseHandler(deps); err == nil {
				t.Fatalf("expected an error when the %s use case is missing, got nil", tc.name)
			}
		})
	}
}
