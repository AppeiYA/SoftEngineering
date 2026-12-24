package http_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	nethttp "net/http"
	"testing"
	"time"

	"github.com/seplatform/backend/internal/adapters/inbound/http"
	"github.com/seplatform/backend/internal/config"
	domaincourse "github.com/seplatform/backend/internal/domain/course"
	"github.com/seplatform/backend/internal/ports/outbound"
	courseuc "github.com/seplatform/backend/internal/usecases/course"
	healthusecase "github.com/seplatform/backend/internal/usecases/health"
)

// memCourseRepo is an in-memory CourseRepository with the same version guard
// as the PostgreSQL adapter. It lets the HTTP tests run the real use cases.
type memCourseRepo struct {
	courses map[string]outbound.StoredCourse
}

func newMemCourseRepo() *memCourseRepo {
	return &memCourseRepo{courses: make(map[string]outbound.StoredCourse)}
}

func (r *memCourseRepo) Create(_ context.Context, c *domaincourse.Course) error {
	key := c.ID().String()
	if _, exists := r.courses[key]; exists {
		return errors.New("duplicate course")
	}
	r.courses[key] = outbound.StoredCourse{Course: c, Version: 1}
	return nil
}

func (r *memCourseRepo) Update(_ context.Context, stored outbound.StoredCourse) error {
	key := stored.Course.ID().String()
	current, ok := r.courses[key]
	if !ok {
		return outbound.ErrCourseNotFound
	}
	if current.Version != stored.Version {
		return outbound.ErrCourseConflict
	}
	r.courses[key] = outbound.StoredCourse{Course: stored.Course, Version: stored.Version + 1}
	return nil
}

func (r *memCourseRepo) FindByID(_ context.Context, id domaincourse.ID) (outbound.StoredCourse, error) {
	stored, ok := r.courses[id.String()]
	if !ok {
		return outbound.StoredCourse{}, outbound.ErrCourseNotFound
	}
	return stored, nil
}

func (r *memCourseRepo) List(_ context.Context, filter outbound.CourseFilter) ([]outbound.StoredCourse, int, error) {
	items := make([]outbound.StoredCourse, 0, len(r.courses))
	for _, stored := range r.courses {
		if filter.OwnerID == "" || stored.Course.IsOwnedBy(filter.OwnerID) {
			items = append(items, stored)
		}
	}
	return items, len(items), nil
}

type sequenceIDs struct {
	next int
}

func (g *sequenceIDs) NewID(context.Context) (string, error) {
	g.next++
	return fmt.Sprintf("id-%d", g.next), nil
}

func newVersionTestServer(t *testing.T) *http.Server {
	t.Helper()

	repo := newMemCourseRepo()
	ids := &sequenceIDs{}
	clock := func() time.Time { return testTime }

	handler, err := http.NewCourseHandler(http.CourseDependencies{
		Create:           courseuc.NewCreateCourse(repo, ids, clock),
		List:             courseuc.NewListCourses(repo),
		Get:              courseuc.NewGetCourse(repo),
		UpdateDetails:    courseuc.NewUpdateCourseDetails(repo, clock),
		AddChapter:       courseuc.NewAddChapter(repo, ids, clock),
		RenameChapter:    courseuc.NewRenameChapter(repo, clock),
		MoveChapter:      courseuc.NewMoveChapter(repo, clock),
		RemoveChapter:    courseuc.NewRemoveChapter(repo, clock),
		PublishChapter:   courseuc.NewPublishChapter(repo, clock),
		UnpublishChapter: courseuc.NewUnpublishChapter(repo, clock),
		PublishCourse:    courseuc.NewPublishCourse(repo, clock),
		UnpublishCourse:  courseuc.NewUnpublishCourse(repo, clock),
	})
	if err != nil {
		t.Fatalf("build course handler: %v", err)
	}

	server, err := http.NewServer(testConfig(config.Development), http.Dependencies{
		Health:        testHealthCheck(),
		Readiness:     healthusecase.NewServiceReadiness(&fakePinger{}),
		PublicCourses: newTestPublicHandler(t, newFakePublicCoursePorts()),
		Authenticator: newFakeAuthenticator(),
		Courses:       handler,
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

func decodeDetail(t *testing.T, body []byte) detailEnvelope {
	t.Helper()

	var env detailEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("decode detail body %q: %v", string(body), err)
	}
	return env
}

// TestCourseVersionRoundTrip runs the whole version contract through the
// HTTP adapter and the real use cases: create returns version 1 and an ETag,
// get returns both, a mutation with the current version increments, a stale
// version returns 409, and a missing or conflicting version returns 400.
func TestCourseVersionRoundTrip(t *testing.T) {
	server := newVersionTestServer(t)

	// Create: version 1 and ETag "course-1".
	res := send(t, server, nethttp.MethodPost, "/me/courses", `{"title":"Go Basics"}`, nil)
	if res.status != nethttp.StatusCreated {
		t.Fatalf("create status = %d, want 201 (body %s)", res.status, res.body)
	}
	if got := res.header.Get("ETag"); got != `"course-1"` {
		t.Fatalf("create ETag = %q, want %q", got, `"course-1"`)
	}
	created := decodeDetail(t, res.body)
	if created.Data.Version != 1 {
		t.Fatalf("create version = %d, want 1", created.Data.Version)
	}
	courseID := created.Data.ID
	coursePath := "/me/courses/" + courseID

	// Get: version 1 and ETag "course-1".
	res = send(t, server, nethttp.MethodGet, coursePath, "", nil)
	if res.status != nethttp.StatusOK {
		t.Fatalf("get status = %d, want 200 (body %s)", res.status, res.body)
	}
	if got := res.header.Get("ETag"); got != `"course-1"` {
		t.Fatalf("get ETag = %q, want %q", got, `"course-1"`)
	}
	got := decodeDetail(t, res.body)
	if got.Data.Version != 1 || got.Data.Title != "Go Basics" {
		t.Fatalf("get body = %+v, want version 1 title Go Basics", got.Data)
	}

	// Mutation with If-Match: version 2 and ETag "course-2".
	res = send(t, server, nethttp.MethodPatch, coursePath, `{"summary":"Updated summary"}`, ifMatch(`"course-1"`))
	if res.status != nethttp.StatusOK {
		t.Fatalf("update status = %d, want 200 (body %s)", res.status, res.body)
	}
	if got := res.header.Get("ETag"); got != `"course-2"` {
		t.Fatalf("update ETag = %q, want %q", got, `"course-2"`)
	}
	updated := decodeDetail(t, res.body)
	if updated.Data.Version != 2 || updated.Data.Summary != "Updated summary" {
		t.Fatalf("update body = %+v, want version 2 with the new summary", updated.Data)
	}

	// Stale If-Match: 409 course_conflict, and the stored course is unchanged.
	res = send(t, server, nethttp.MethodPatch, coursePath, `{"summary":"Stale summary"}`, ifMatch(`"course-1"`))
	if res.status != nethttp.StatusConflict {
		t.Fatalf("stale update status = %d, want 409 (body %s)", res.status, res.body)
	}
	if got := errorBody(t, res.body).Error.Code; got != "course_conflict" {
		t.Fatalf("stale update code = %q, want course_conflict", got)
	}

	res = send(t, server, nethttp.MethodGet, coursePath, "", nil)
	if res.status != nethttp.StatusOK {
		t.Fatalf("get after stale status = %d, want 200", res.status)
	}
	afterStale := decodeDetail(t, res.body)
	if afterStale.Data.Version != 2 || afterStale.Data.Summary != "Updated summary" {
		t.Fatalf("course after stale = %+v, want version 2 with Updated summary", afterStale.Data)
	}

	// Missing version: 400 version_required.
	res = send(t, server, nethttp.MethodPatch, coursePath, `{"summary":"No version"}`, nil)
	if res.status != nethttp.StatusBadRequest {
		t.Fatalf("missing version status = %d, want 400 (body %s)", res.status, res.body)
	}
	if got := errorBody(t, res.body).Error.Code; got != "version_required" {
		t.Fatalf("missing version code = %q, want version_required", got)
	}

	// Body expectedVersion alone: accepted, version 3.
	res = send(t, server, nethttp.MethodPatch, coursePath, `{"title":"Advanced Go","expectedVersion":2}`, nil)
	if res.status != nethttp.StatusOK {
		t.Fatalf("body version status = %d, want 200 (body %s)", res.status, res.body)
	}
	third := decodeDetail(t, res.body)
	if third.Data.Version != 3 || third.Data.Title != "Advanced Go" {
		t.Fatalf("body version result = %+v, want version 3 with Advanced Go", third.Data)
	}
	if got := res.header.Get("ETag"); got != `"course-3"` {
		t.Fatalf("body version ETag = %q, want %q", got, `"course-3"`)
	}

	// If-Match and body expectedVersion differ: 400 version_mismatch.
	res = send(t, server, nethttp.MethodPatch, coursePath, `{"title":"Mismatch","expectedVersion":2}`, ifMatch(`"course-3"`))
	if res.status != nethttp.StatusBadRequest {
		t.Fatalf("version mismatch status = %d, want 400 (body %s)", res.status, res.body)
	}
	if got := errorBody(t, res.body).Error.Code; got != "version_mismatch" {
		t.Fatalf("version mismatch code = %q, want version_mismatch", got)
	}

	// Add chapter with the current version: version 4 and a chapter.
	res = send(t, server, nethttp.MethodPost, coursePath+"/chapters", `{"title":"Chapter 1"}`, ifMatch(`"course-3"`))
	if res.status != nethttp.StatusCreated {
		t.Fatalf("add chapter status = %d, want 201 (body %s)", res.status, res.body)
	}
	withChapter := decodeDetail(t, res.body)
	if withChapter.Data.Version != 4 || len(withChapter.Data.Chapters) != 1 {
		t.Fatalf("add chapter result = %+v, want version 4 with one chapter", withChapter.Data)
	}

	// List shows the current version of the course.
	res = send(t, server, nethttp.MethodGet, "/me/courses", "", nil)
	if res.status != nethttp.StatusOK {
		t.Fatalf("list status = %d, want 200 (body %s)", res.status, res.body)
	}
	var list listEnvelope
	if err := json.Unmarshal(res.body, &list); err != nil {
		t.Fatalf("decode list body %q: %v", string(res.body), err)
	}
	if len(list.Data.Items) != 1 || list.Data.Items[0].Version != 4 {
		t.Fatalf("list items = %+v, want one item at version 4", list.Data.Items)
	}
}

// TestAuthorCannotSeeOrChangeAnotherAuthorsCourse runs the real use cases
// with two authors and a student. Another author gets the same not-found
// response as for a missing course; a student gets forbidden; the author list
// only returns own courses.
func TestAuthorCannotSeeOrChangeAnotherAuthorsCourse(t *testing.T) {
	server := newVersionTestServer(t)

	res := send(t, server, nethttp.MethodPost, "/me/courses", `{"title":"Go Basics"}`, nil)
	if res.status != nethttp.StatusCreated {
		t.Fatalf("create status = %d, want 201 (body %s)", res.status, res.body)
	}
	created := decodeDetail(t, res.body)
	coursePath := "/me/courses/" + created.Data.ID

	// Another author cannot read or change the course.
	res = sendAs(t, server, testOtherAuthorToken, nethttp.MethodGet, coursePath, "", nil)
	if res.status != nethttp.StatusNotFound {
		t.Fatalf("other author get status = %d, want 404 (body %s)", res.status, res.body)
	}
	if got := errorBody(t, res.body).Error.Code; got != "course_not_found" {
		t.Fatalf("other author get code = %q, want course_not_found", got)
	}

	res = sendAs(t, server, testOtherAuthorToken, nethttp.MethodPatch, coursePath, `{"title":"Stolen"}`, ifMatch(`"course-1"`))
	if res.status != nethttp.StatusNotFound {
		t.Fatalf("other author update status = %d, want 404 (body %s)", res.status, res.body)
	}

	// The stored course is unchanged.
	res = send(t, server, nethttp.MethodGet, coursePath, "", nil)
	if res.status != nethttp.StatusOK {
		t.Fatalf("owner get status = %d, want 200 (body %s)", res.status, res.body)
	}
	after := decodeDetail(t, res.body)
	if after.Data.Title != "Go Basics" || after.Data.Version != 1 {
		t.Fatalf("course after cross-author update = %+v, want unchanged version 1", after.Data)
	}

	// A student cannot use the author routes at all.
	res = sendAs(t, server, testStudentToken, nethttp.MethodGet, coursePath, "", nil)
	if res.status != nethttp.StatusForbidden {
		t.Fatalf("student get status = %d, want 403 (body %s)", res.status, res.body)
	}
	if got := errorBody(t, res.body).Error.Code; got != "author_role_required" {
		t.Fatalf("student get code = %q, want author_role_required", got)
	}

	// The other author's list does not contain the course; the owner's does.
	res = sendAs(t, server, testOtherAuthorToken, nethttp.MethodGet, "/me/courses", "", nil)
	if res.status != nethttp.StatusOK {
		t.Fatalf("other author list status = %d, want 200 (body %s)", res.status, res.body)
	}
	var otherList listEnvelope
	if err := json.Unmarshal(res.body, &otherList); err != nil {
		t.Fatalf("decode other list body %q: %v", string(res.body), err)
	}
	if len(otherList.Data.Items) != 0 || otherList.Data.Total != 0 {
		t.Fatalf("other author list = %+v, want no items", otherList.Data)
	}

	res = send(t, server, nethttp.MethodGet, "/me/courses", "", nil)
	if res.status != nethttp.StatusOK {
		t.Fatalf("owner list status = %d, want 200 (body %s)", res.status, res.body)
	}
	var ownerList listEnvelope
	if err := json.Unmarshal(res.body, &ownerList); err != nil {
		t.Fatalf("decode owner list body %q: %v", string(res.body), err)
	}
	if len(ownerList.Data.Items) != 1 || ownerList.Data.Items[0].ID != created.Data.ID {
		t.Fatalf("owner list = %+v, want one item %s", ownerList.Data, created.Data.ID)
	}
}
