package course_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/seplatform/backend/internal/domain/chapter"
	domaincourse "github.com/seplatform/backend/internal/domain/course"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
	courseuc "github.com/seplatform/backend/internal/usecases/course"
)

var testBase = time.Date(2026, time.December, 12, 10, 0, 0, 0, time.UTC)

// authorActor owns the seeded courses. The other actors are used by the
// role and ownership tests.
var (
	authorActor  = inbound.Identity{UserID: "user-1", Roles: []inbound.Role{inbound.RoleStudent, inbound.RoleAuthor}}
	studentActor = inbound.Identity{UserID: "user-2", Roles: []inbound.Role{inbound.RoleStudent}}
	otherAuthor  = inbound.Identity{UserID: "user-3", Roles: []inbound.Role{inbound.RoleStudent, inbound.RoleAuthor}}
)

// fakeRepo is an in-memory CourseRepository. It stores the aggregate pointer
// and a version, so a change made through a use case is visible to the next
// load and a stale save is refused, like the PostgreSQL adapter does.
type fakeRepo struct {
	courses    map[string]outbound.StoredCourse
	createErr  error
	updateErr  error
	findErr    error
	listErr    error
	creates    int
	updates    int
	lastFilter outbound.CourseFilter
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{courses: make(map[string]outbound.StoredCourse)}
}

func (r *fakeRepo) Create(_ context.Context, c *domaincourse.Course) error {
	if r.createErr != nil {
		return r.createErr
	}
	r.creates++
	r.courses[c.ID().String()] = outbound.StoredCourse{Course: c, Version: 1}
	return nil
}

func (r *fakeRepo) Update(_ context.Context, stored outbound.StoredCourse) error {
	if r.updateErr != nil {
		return r.updateErr
	}
	key := stored.Course.ID().String()
	current, ok := r.courses[key]
	if !ok {
		return outbound.ErrCourseNotFound
	}
	if current.Version != stored.Version {
		return outbound.ErrCourseConflict
	}
	r.updates++
	r.courses[key] = outbound.StoredCourse{Course: stored.Course, Version: stored.Version + 1}
	return nil
}

func (r *fakeRepo) FindByID(_ context.Context, id domaincourse.ID) (outbound.StoredCourse, error) {
	if r.findErr != nil {
		return outbound.StoredCourse{}, r.findErr
	}
	stored, ok := r.courses[id.String()]
	if !ok {
		return outbound.StoredCourse{}, outbound.ErrCourseNotFound
	}
	return stored, nil
}

func (r *fakeRepo) List(_ context.Context, filter outbound.CourseFilter) ([]outbound.StoredCourse, int, error) {
	r.lastFilter = filter
	if r.listErr != nil {
		return nil, 0, r.listErr
	}
	items := make([]outbound.StoredCourse, 0, len(r.courses))
	for _, stored := range r.courses {
		if filter.OwnerID == "" || stored.Course.IsOwnedBy(filter.OwnerID) {
			items = append(items, stored)
		}
	}
	return items, len(items), nil
}

type fakeIDs struct {
	n   int
	err error
}

func (g *fakeIDs) NewID(context.Context) (string, error) {
	if g.err != nil {
		return "", g.err
	}
	g.n++
	return fmt.Sprintf("id-%d", g.n), nil
}

// newClock returns a clock that moves one minute forward on each call.
func newClock(start time.Time) func() time.Time {
	current := start
	return func() time.Time {
		current = current.Add(time.Minute)
		return current
	}
}

// seedCourse stores a draft course with the given number of draft chapters.
func seedCourse(t *testing.T, repo *fakeRepo, chapters int) *domaincourse.Course {
	t.Helper()

	clock := newClock(testBase)
	title, err := domaincourse.NewTitle("Go Basics")
	if err != nil {
		t.Fatalf("build title: %v", err)
	}
	summary, err := domaincourse.NewSummary("An introduction.")
	if err != nil {
		t.Fatalf("build summary: %v", err)
	}
	id, err := domaincourse.NewID("course-1")
	if err != nil {
		t.Fatalf("build course id: %v", err)
	}

	c, err := domaincourse.New(id, "user-1", title, summary, clock())
	if err != nil {
		t.Fatalf("new course: %v", err)
	}

	for i := 1; i <= chapters; i++ {
		chTitle, err := chapter.NewTitle(fmt.Sprintf("Chapter %d", i))
		if err != nil {
			t.Fatalf("build chapter title: %v", err)
		}
		chID, err := chapter.NewID(fmt.Sprintf("chapter-%d", i))
		if err != nil {
			t.Fatalf("build chapter id: %v", err)
		}
		if _, err := c.AddChapter(chID, chTitle, clock()); err != nil {
			t.Fatalf("add chapter %d: %v", i, err)
		}
	}

	repo.courses[c.ID().String()] = outbound.StoredCourse{Course: c, Version: 1}
	return c
}

func wantKind(t *testing.T, err error, kind customerrors.Kind) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error of kind %s, got nil", kind)
	}
	if got := customerrors.KindOf(err); got != kind {
		t.Fatalf("kind = %s, want %s (error: %v)", got, kind, err)
	}
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with code %s, got nil", code)
	}
	if got := customerrors.CodeOf(err); got != code {
		t.Fatalf("code = %s, want %s (error: %v)", got, code, err)
	}
}

func TestCreateCourseStoresDraft(t *testing.T) {
	repo := newFakeRepo()
	uc := courseuc.NewCreateCourse(repo, &fakeIDs{}, newClock(testBase))

	view, err := uc.Create(context.Background(), inbound.CreateCourseInput{Actor: authorActor,
		Title:   "  Go Basics  ",
		Summary: " An introduction. ",
	})
	if err != nil {
		t.Fatalf("create course: %v", err)
	}

	if view.ID != "id-1" {
		t.Fatalf("id = %q, want id-1", view.ID)
	}
	if view.Title != "Go Basics" {
		t.Fatalf("title = %q, want Go Basics", view.Title)
	}
	if view.Status != "draft" {
		t.Fatalf("status = %q, want draft", view.Status)
	}
	if view.Version != 1 {
		t.Fatalf("version = %d, want 1", view.Version)
	}
	if view.Chapters == nil || len(view.Chapters) != 0 {
		t.Fatalf("chapters = %v, want an empty list", view.Chapters)
	}
	if repo.creates != 1 {
		t.Fatalf("create calls = %d, want 1", repo.creates)
	}
}

func TestCreateCourseRejectsEmptyTitle(t *testing.T) {
	uc := courseuc.NewCreateCourse(newFakeRepo(), &fakeIDs{}, newClock(testBase))

	_, err := uc.Create(context.Background(), inbound.CreateCourseInput{Actor: authorActor, Title: "  "})
	wantCode(t, err, "course_title_invalid")
	wantKind(t, err, customerrors.KindInvalid)
}

func TestCreateCourseKeepsRepositoryCause(t *testing.T) {
	cause := errors.New("disk is full")
	repo := newFakeRepo()
	repo.createErr = cause
	uc := courseuc.NewCreateCourse(repo, &fakeIDs{}, newClock(testBase))

	_, err := uc.Create(context.Background(), inbound.CreateCourseInput{Actor: authorActor, Title: "Go Basics"})
	wantCode(t, err, "course_create_failed")
	wantKind(t, err, customerrors.KindInternal)
	if !errors.Is(err, cause) {
		t.Fatalf("error does not keep its cause: %v", err)
	}
}

func TestCreateCourseKeepsIDGeneratorCause(t *testing.T) {
	cause := errors.New("random source failed")
	uc := courseuc.NewCreateCourse(newFakeRepo(), &fakeIDs{err: cause}, newClock(testBase))

	_, err := uc.Create(context.Background(), inbound.CreateCourseInput{Actor: authorActor, Title: "Go Basics"})
	wantCode(t, err, "course_id_generation_failed")
	wantKind(t, err, customerrors.KindInternal)
	if !errors.Is(err, cause) {
		t.Fatalf("error does not keep its cause: %v", err)
	}
}

func TestListCoursesUsesDefaults(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 2)
	uc := courseuc.NewListCourses(repo)

	list, err := uc.List(context.Background(), inbound.ListCoursesInput{Actor: authorActor})
	if err != nil {
		t.Fatalf("list courses: %v", err)
	}

	if list.Page != 1 || list.PageSize != 20 {
		t.Fatalf("paging = %d/%d, want 1/20", list.Page, list.PageSize)
	}
	if repo.lastFilter != (outbound.CourseFilter{OwnerID: "user-1", Limit: 20, Offset: 0}) {
		t.Fatalf("filter = %+v, want owner user-1, limit 20, offset 0", repo.lastFilter)
	}
	if len(list.Items) != 1 || list.Total != 1 {
		t.Fatalf("items = %d total = %d, want 1 and 1", len(list.Items), list.Total)
	}
	if list.Items[0].ChapterCount != 2 {
		t.Fatalf("chapter count = %d, want 2", list.Items[0].ChapterCount)
	}
	if list.Items[0].Version != 1 {
		t.Fatalf("item version = %d, want 1", list.Items[0].Version)
	}
}

func TestListCoursesClampsPageSize(t *testing.T) {
	repo := newFakeRepo()
	uc := courseuc.NewListCourses(repo)

	list, err := uc.List(context.Background(), inbound.ListCoursesInput{Actor: authorActor, Page: 2, PageSize: 500})
	if err != nil {
		t.Fatalf("list courses: %v", err)
	}

	if list.Page != 2 || list.PageSize != 100 {
		t.Fatalf("paging = %d/%d, want 2/100", list.Page, list.PageSize)
	}
	if repo.lastFilter.Offset != 100 {
		t.Fatalf("offset = %d, want 100", repo.lastFilter.Offset)
	}
}

func TestListCoursesKeepsRepositoryCause(t *testing.T) {
	cause := errors.New("query timeout")
	repo := newFakeRepo()
	repo.listErr = cause
	uc := courseuc.NewListCourses(repo)

	_, err := uc.List(context.Background(), inbound.ListCoursesInput{Actor: authorActor})
	wantCode(t, err, "course_list_failed")
	wantKind(t, err, customerrors.KindInternal)
	if !errors.Is(err, cause) {
		t.Fatalf("error does not keep its cause: %v", err)
	}
}

func TestGetCourseReturnsChaptersInOrder(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 2)
	uc := courseuc.NewGetCourse(repo)

	view, err := uc.Get(context.Background(), inbound.GetCourseInput{Actor: authorActor, CourseID: "course-1"})
	if err != nil {
		t.Fatalf("get course: %v", err)
	}

	if len(view.Chapters) != 2 {
		t.Fatalf("chapters = %d, want 2", len(view.Chapters))
	}
	if view.Chapters[0].Position != 1 || view.Chapters[0].ID != "chapter-1" {
		t.Fatalf("first chapter = %+v, want chapter-1 at 1", view.Chapters[0])
	}
	if view.Chapters[1].Position != 2 || view.Chapters[1].ID != "chapter-2" {
		t.Fatalf("second chapter = %+v, want chapter-2 at 2", view.Chapters[1])
	}
	if view.Version != 1 {
		t.Fatalf("version = %d, want 1", view.Version)
	}
}

func TestGetCourseMapsNotFound(t *testing.T) {
	uc := courseuc.NewGetCourse(newFakeRepo())

	_, err := uc.Get(context.Background(), inbound.GetCourseInput{Actor: authorActor, CourseID: "missing"})
	wantCode(t, err, "course_not_found")
	wantKind(t, err, customerrors.KindNotFound)
}

func TestGetCourseRejectsBadID(t *testing.T) {
	uc := courseuc.NewGetCourse(newFakeRepo())

	_, err := uc.Get(context.Background(), inbound.GetCourseInput{Actor: authorActor, CourseID: "  "})
	wantCode(t, err, "course_id_invalid")
	wantKind(t, err, customerrors.KindInvalid)
}

func TestGetCourseKeepsRepositoryCause(t *testing.T) {
	cause := errors.New("connection refused")
	repo := newFakeRepo()
	repo.findErr = cause
	uc := courseuc.NewGetCourse(repo)

	_, err := uc.Get(context.Background(), inbound.GetCourseInput{Actor: authorActor, CourseID: "course-1"})
	wantCode(t, err, "course_load_failed")
	wantKind(t, err, customerrors.KindInternal)
	if !errors.Is(err, cause) {
		t.Fatalf("error does not keep its cause: %v", err)
	}
}

func TestUpdateCourseDetailsChangesBoth(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 0)
	uc := courseuc.NewUpdateCourseDetails(repo, newClock(testBase.Add(30*time.Minute)))

	title := "  Advanced Go  "
	summary := "  Deeper topics.  "
	view, err := uc.UpdateDetails(context.Background(), inbound.UpdateCourseDetailsInput{Actor: authorActor,
		CourseID:        "course-1",
		Title:           &title,
		Summary:         &summary,
		ExpectedVersion: 1,
	})
	if err != nil {
		t.Fatalf("update details: %v", err)
	}

	if view.Title != "Advanced Go" || view.Summary != "Deeper topics." {
		t.Fatalf("view = %q / %q, want Advanced Go / Deeper topics.", view.Title, view.Summary)
	}
	if view.Version != 2 {
		t.Fatalf("version = %d, want 2", view.Version)
	}
	if repo.updates != 1 {
		t.Fatalf("update calls = %d, want 1", repo.updates)
	}
}

func TestUpdateCourseDetailsChangesOnlySummary(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 0)
	uc := courseuc.NewUpdateCourseDetails(repo, newClock(testBase.Add(30*time.Minute)))

	summary := "New summary"
	view, err := uc.UpdateDetails(context.Background(), inbound.UpdateCourseDetailsInput{Actor: authorActor,
		CourseID:        "course-1",
		Summary:         &summary,
		ExpectedVersion: 1,
	})
	if err != nil {
		t.Fatalf("update details: %v", err)
	}

	if view.Title != "Go Basics" {
		t.Fatalf("title = %q, want the stored title Go Basics", view.Title)
	}
	if view.Summary != "New summary" {
		t.Fatalf("summary = %q, want New summary", view.Summary)
	}
}

func TestUpdateCourseDetailsRejectsEmptyInput(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 0)
	uc := courseuc.NewUpdateCourseDetails(repo, newClock(testBase.Add(30*time.Minute)))

	_, err := uc.UpdateDetails(context.Background(), inbound.UpdateCourseDetailsInput{Actor: authorActor, CourseID: "course-1"})
	wantCode(t, err, "course_update_empty")
	wantKind(t, err, customerrors.KindInvalid)
	if repo.updates != 0 {
		t.Fatalf("update calls = %d, want 0", repo.updates)
	}
}

func TestAddChapterAppendsDraft(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 1)
	uc := courseuc.NewAddChapter(repo, &fakeIDs{}, newClock(testBase.Add(30*time.Minute)))

	view, err := uc.AddChapter(context.Background(), inbound.AddChapterInput{Actor: authorActor,
		CourseID:        "course-1",
		Title:           "Second steps",
		ExpectedVersion: 1,
	})
	if err != nil {
		t.Fatalf("add chapter: %v", err)
	}

	if view.Version != 2 {
		t.Fatalf("version = %d, want 2", view.Version)
	}
	if len(view.Chapters) != 2 {
		t.Fatalf("chapters = %d, want 2", len(view.Chapters))
	}
	added := view.Chapters[1]
	if added.ID != "id-1" || added.Position != 2 || added.Status != "draft" {
		t.Fatalf("added chapter = %+v, want id-1 at 2 as draft", added)
	}
}

func TestAddChapterRequiresDraftCourse(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 1)
	publishChapter := courseuc.NewPublishChapter(repo, newClock(testBase.Add(20*time.Minute)))
	if _, err := publishChapter.PublishChapter(context.Background(), inbound.PublishChapterInput{Actor: authorActor,
		CourseID:        "course-1",
		ChapterID:       "chapter-1",
		ExpectedVersion: 1,
	}); err != nil {
		t.Fatalf("publish chapter: %v", err)
	}
	publish := courseuc.NewPublishCourse(repo, newClock(testBase.Add(25*time.Minute)))
	if _, err := publish.Publish(context.Background(), inbound.PublishCourseInput{Actor: authorActor, CourseID: "course-1", ExpectedVersion: 2}); err != nil {
		t.Fatalf("publish course: %v", err)
	}

	uc := courseuc.NewAddChapter(repo, &fakeIDs{}, newClock(testBase.Add(30*time.Minute)))
	_, err := uc.AddChapter(context.Background(), inbound.AddChapterInput{Actor: authorActor, CourseID: "course-1", Title: "Late", ExpectedVersion: 3})
	wantCode(t, err, "course_not_draft")
	wantKind(t, err, customerrors.KindConflict)
}

func TestUpdateCourseDetailsKeepsRepositoryCause(t *testing.T) {
	cause := errors.New("deadlock detected")
	repo := newFakeRepo()
	seedCourse(t, repo, 0)
	repo.updateErr = cause
	uc := courseuc.NewUpdateCourseDetails(repo, newClock(testBase.Add(30*time.Minute)))

	summary := "New summary"
	_, err := uc.UpdateDetails(context.Background(), inbound.UpdateCourseDetailsInput{Actor: authorActor,
		CourseID:        "course-1",
		Summary:         &summary,
		ExpectedVersion: 1,
	})
	wantCode(t, err, "course_update_failed")
	wantKind(t, err, customerrors.KindInternal)
	if !errors.Is(err, cause) {
		t.Fatalf("error does not keep its cause: %v", err)
	}
}

func TestAddChapterKeepsIDGeneratorCause(t *testing.T) {
	cause := errors.New("random source failed")
	repo := newFakeRepo()
	seedCourse(t, repo, 0)
	uc := courseuc.NewAddChapter(repo, &fakeIDs{err: cause}, newClock(testBase.Add(30*time.Minute)))

	_, err := uc.AddChapter(context.Background(), inbound.AddChapterInput{Actor: authorActor,
		CourseID:        "course-1",
		Title:           "First steps",
		ExpectedVersion: 1,
	})
	wantCode(t, err, "chapter_id_generation_failed")
	wantKind(t, err, customerrors.KindInternal)
	if !errors.Is(err, cause) {
		t.Fatalf("error does not keep its cause: %v", err)
	}
}

func TestSaveCourseMapsVersionConflict(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 0)
	repo.updateErr = outbound.ErrCourseConflict
	uc := courseuc.NewUpdateCourseDetails(repo, newClock(testBase.Add(30*time.Minute)))

	summary := "New summary"
	_, err := uc.UpdateDetails(context.Background(), inbound.UpdateCourseDetailsInput{Actor: authorActor,
		CourseID:        "course-1",
		Summary:         &summary,
		ExpectedVersion: 1,
	})
	wantCode(t, err, "course_conflict")
	wantKind(t, err, customerrors.KindConflict)
}

func TestRenameChapter(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 1)
	uc := courseuc.NewRenameChapter(repo, newClock(testBase.Add(30*time.Minute)))

	view, err := uc.RenameChapter(context.Background(), inbound.RenameChapterInput{Actor: authorActor,
		CourseID:        "course-1",
		ChapterID:       "chapter-1",
		Title:           "  Start here  ",
		ExpectedVersion: 1,
	})
	if err != nil {
		t.Fatalf("rename chapter: %v", err)
	}

	if view.Version != 2 {
		t.Fatalf("version = %d, want 2", view.Version)
	}
	if view.Chapters[0].Title != "Start here" {
		t.Fatalf("title = %q, want Start here", view.Chapters[0].Title)
	}
	if repo.updates != 1 {
		t.Fatalf("update calls = %d, want 1", repo.updates)
	}
}

func TestRenameChapterRejectsUnknownChapter(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 1)
	uc := courseuc.NewRenameChapter(repo, newClock(testBase.Add(30*time.Minute)))

	_, err := uc.RenameChapter(context.Background(), inbound.RenameChapterInput{Actor: authorActor,
		CourseID:        "course-1",
		ChapterID:       "chapter-9",
		Title:           "Nowhere",
		ExpectedVersion: 1,
	})
	wantCode(t, err, "chapter_not_found")
	wantKind(t, err, customerrors.KindNotFound)
}

func TestMoveChapterReorders(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 3)
	uc := courseuc.NewMoveChapter(repo, newClock(testBase.Add(30*time.Minute)))

	view, err := uc.MoveChapter(context.Background(), inbound.MoveChapterInput{Actor: authorActor,
		CourseID:        "course-1",
		ChapterID:       "chapter-3",
		Position:        1,
		ExpectedVersion: 1,
	})
	if err != nil {
		t.Fatalf("move chapter: %v", err)
	}

	if view.Version != 2 {
		t.Fatalf("version = %d, want 2", view.Version)
	}

	want := []string{"chapter-3", "chapter-1", "chapter-2"}
	for i, id := range want {
		if view.Chapters[i].ID != id {
			t.Fatalf("chapter %d = %s, want %s", i, view.Chapters[i].ID, id)
		}
		if view.Chapters[i].Position != i+1 {
			t.Fatalf("position %d = %d, want %d", i, view.Chapters[i].Position, i+1)
		}
	}
}

func TestRemoveChapterMapsChapterWithLessonsConflict(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 2)
	repo.updateErr = outbound.ErrChapterHasLessons
	uc := courseuc.NewRemoveChapter(repo, newClock(testBase.Add(30*time.Minute)))

	_, err := uc.RemoveChapter(context.Background(), inbound.RemoveChapterInput{Actor: authorActor,
		CourseID:        "course-1",
		ChapterID:       "chapter-1",
		ExpectedVersion: 1,
	})
	wantCode(t, err, "chapter_has_lessons")
	wantKind(t, err, customerrors.KindConflict)
}

func TestRemoveChapterClosesGap(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 2)
	uc := courseuc.NewRemoveChapter(repo, newClock(testBase.Add(30*time.Minute)))

	view, err := uc.RemoveChapter(context.Background(), inbound.RemoveChapterInput{Actor: authorActor,
		CourseID:        "course-1",
		ChapterID:       "chapter-1",
		ExpectedVersion: 1,
	})
	if err != nil {
		t.Fatalf("remove chapter: %v", err)
	}

	if view.Version != 2 {
		t.Fatalf("version = %d, want 2", view.Version)
	}

	if len(view.Chapters) != 1 {
		t.Fatalf("chapters = %d, want 1", len(view.Chapters))
	}
	if view.Chapters[0].ID != "chapter-2" || view.Chapters[0].Position != 1 {
		t.Fatalf("chapter = %+v, want chapter-2 at 1", view.Chapters[0])
	}
}

func TestPublishChapter(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 1)
	uc := courseuc.NewPublishChapter(repo, newClock(testBase.Add(30*time.Minute)))

	view, err := uc.PublishChapter(context.Background(), inbound.PublishChapterInput{Actor: authorActor,
		CourseID:        "course-1",
		ChapterID:       "chapter-1",
		ExpectedVersion: 1,
	})
	if err != nil {
		t.Fatalf("publish chapter: %v", err)
	}

	if view.Version != 2 {
		t.Fatalf("version = %d, want 2", view.Version)
	}
	if view.Chapters[0].Status != "published" {
		t.Fatalf("chapter status = %q, want published", view.Chapters[0].Status)
	}
	if view.Status != "draft" {
		t.Fatalf("course status = %q, want draft", view.Status)
	}
}

func TestUnpublishChapterRequiresDraftCourse(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 1)

	publishChapter := courseuc.NewPublishChapter(repo, newClock(testBase.Add(20*time.Minute)))
	if _, err := publishChapter.PublishChapter(context.Background(), inbound.PublishChapterInput{Actor: authorActor,
		CourseID:        "course-1",
		ChapterID:       "chapter-1",
		ExpectedVersion: 1,
	}); err != nil {
		t.Fatalf("publish chapter: %v", err)
	}
	publish := courseuc.NewPublishCourse(repo, newClock(testBase.Add(25*time.Minute)))
	if _, err := publish.Publish(context.Background(), inbound.PublishCourseInput{Actor: authorActor, CourseID: "course-1", ExpectedVersion: 2}); err != nil {
		t.Fatalf("publish course: %v", err)
	}

	uc := courseuc.NewUnpublishChapter(repo, newClock(testBase.Add(30*time.Minute)))
	_, err := uc.UnpublishChapter(context.Background(), inbound.UnpublishChapterInput{Actor: authorActor,
		CourseID:        "course-1",
		ChapterID:       "chapter-1",
		ExpectedVersion: 3,
	})
	wantCode(t, err, "course_not_draft")
	wantKind(t, err, customerrors.KindConflict)
}

func TestPublishCourse(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 1)

	publishChapter := courseuc.NewPublishChapter(repo, newClock(testBase.Add(20*time.Minute)))
	if _, err := publishChapter.PublishChapter(context.Background(), inbound.PublishChapterInput{Actor: authorActor,
		CourseID:        "course-1",
		ChapterID:       "chapter-1",
		ExpectedVersion: 1,
	}); err != nil {
		t.Fatalf("publish chapter: %v", err)
	}

	uc := courseuc.NewPublishCourse(repo, newClock(testBase.Add(30*time.Minute)))
	view, err := uc.Publish(context.Background(), inbound.PublishCourseInput{Actor: authorActor, CourseID: "course-1", ExpectedVersion: 2})
	if err != nil {
		t.Fatalf("publish course: %v", err)
	}

	if view.Version != 3 {
		t.Fatalf("version = %d, want 3", view.Version)
	}
	if view.Status != "published" {
		t.Fatalf("status = %q, want published", view.Status)
	}
}

func TestPublishCourseRejectsDraftChapter(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 1)

	uc := courseuc.NewPublishCourse(repo, newClock(testBase.Add(30*time.Minute)))
	_, err := uc.Publish(context.Background(), inbound.PublishCourseInput{Actor: authorActor, CourseID: "course-1", ExpectedVersion: 1})
	wantCode(t, err, "chapter_not_published")
	wantKind(t, err, customerrors.KindConflict)
}

func TestUnpublishCourseKeepsChapterState(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 1)

	publishChapter := courseuc.NewPublishChapter(repo, newClock(testBase.Add(20*time.Minute)))
	if _, err := publishChapter.PublishChapter(context.Background(), inbound.PublishChapterInput{Actor: authorActor,
		CourseID:        "course-1",
		ChapterID:       "chapter-1",
		ExpectedVersion: 1,
	}); err != nil {
		t.Fatalf("publish chapter: %v", err)
	}
	publish := courseuc.NewPublishCourse(repo, newClock(testBase.Add(25*time.Minute)))
	if _, err := publish.Publish(context.Background(), inbound.PublishCourseInput{Actor: authorActor, CourseID: "course-1", ExpectedVersion: 2}); err != nil {
		t.Fatalf("publish course: %v", err)
	}

	uc := courseuc.NewUnpublishCourse(repo, newClock(testBase.Add(30*time.Minute)))
	view, err := uc.Unpublish(context.Background(), inbound.UnpublishCourseInput{Actor: authorActor, CourseID: "course-1", ExpectedVersion: 3})
	if err != nil {
		t.Fatalf("unpublish course: %v", err)
	}

	if view.Version != 4 {
		t.Fatalf("version = %d, want 4", view.Version)
	}
	if view.Status != "draft" {
		t.Fatalf("status = %q, want draft", view.Status)
	}
	if view.Chapters[0].Status != "published" {
		t.Fatalf("chapter status = %q, want published", view.Chapters[0].Status)
	}
}

func TestMutationRejectsMissingExpectedVersion(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 0)
	uc := courseuc.NewUpdateCourseDetails(repo, newClock(testBase.Add(30*time.Minute)))

	summary := "New summary"
	_, err := uc.UpdateDetails(context.Background(), inbound.UpdateCourseDetailsInput{Actor: authorActor,
		CourseID: "course-1",
		Summary:  &summary,
	})
	wantCode(t, err, "version_required")
	wantKind(t, err, customerrors.KindInvalid)
	if repo.updates != 0 {
		t.Fatalf("update calls = %d, want 0", repo.updates)
	}
}

func TestMutationRejectsStaleExpectedVersion(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 0)
	uc := courseuc.NewUpdateCourseDetails(repo, newClock(testBase.Add(30*time.Minute)))

	summary := "New summary"
	if _, err := uc.UpdateDetails(context.Background(), inbound.UpdateCourseDetailsInput{Actor: authorActor,
		CourseID:        "course-1",
		Summary:         &summary,
		ExpectedVersion: 1,
	}); err != nil {
		t.Fatalf("first update: %v", err)
	}

	// The stored version is now 2, so the old version 1 is stale.
	title := "Stale title"
	_, err := uc.UpdateDetails(context.Background(), inbound.UpdateCourseDetailsInput{Actor: authorActor,
		CourseID:        "course-1",
		Title:           &title,
		ExpectedVersion: 1,
	})
	wantCode(t, err, "course_conflict")
	wantKind(t, err, customerrors.KindConflict)
	if repo.updates != 1 {
		t.Fatalf("update calls = %d, want 1", repo.updates)
	}

	view, err := courseuc.NewGetCourse(repo).Get(context.Background(), inbound.GetCourseInput{Actor: authorActor, CourseID: "course-1"})
	if err != nil {
		t.Fatalf("get course: %v", err)
	}
	if view.Title != "Go Basics" || view.Summary != "New summary" {
		t.Fatalf("stored view = %q / %q, want the first update kept", view.Title, view.Summary)
	}
	if view.Version != 2 {
		t.Fatalf("version = %d, want 2", view.Version)
	}
}

func TestStaleVersionCheckDoesNotChangeAggregate(t *testing.T) {
	repo := newFakeRepo()
	c := seedCourse(t, repo, 1)
	uc := courseuc.NewRenameChapter(repo, newClock(testBase.Add(30*time.Minute)))

	_, err := uc.RenameChapter(context.Background(), inbound.RenameChapterInput{Actor: authorActor,
		CourseID:        "course-1",
		ChapterID:       "chapter-1",
		Title:           "Changed",
		ExpectedVersion: 5,
	})
	wantCode(t, err, "course_conflict")
	wantKind(t, err, customerrors.KindConflict)
	if c.Chapters()[0].Title().String() != "Chapter 1" {
		t.Fatalf("chapter title = %q, want Chapter 1", c.Chapters()[0].Title().String())
	}
}

func TestCreateCourseStoresOwnerFromIdentity(t *testing.T) {
	repo := newFakeRepo()
	uc := courseuc.NewCreateCourse(repo, &fakeIDs{}, newClock(testBase))

	_, err := uc.Create(context.Background(), inbound.CreateCourseInput{Actor: authorActor, Title: "Go Basics"})
	if err != nil {
		t.Fatalf("create course: %v", err)
	}

	stored, ok := repo.courses["id-1"]
	if !ok {
		t.Fatal("course was not stored")
	}
	if stored.Course.OwnerID() != "user-1" {
		t.Fatalf("owner = %q, want user-1 from the identity", stored.Course.OwnerID())
	}
}

func TestCourseUseCasesRequireAuthorRole(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 1)

	cases := []struct {
		name string
		call func() error
	}{
		{
			name: "create",
			call: func() error {
				_, err := courseuc.NewCreateCourse(repo, &fakeIDs{}, newClock(testBase)).Create(context.Background(), inbound.CreateCourseInput{Actor: studentActor, Title: "Go"})
				return err
			},
		},
		{
			name: "list",
			call: func() error {
				_, err := courseuc.NewListCourses(repo).List(context.Background(), inbound.ListCoursesInput{Actor: studentActor})
				return err
			},
		},
		{
			name: "get",
			call: func() error {
				_, err := courseuc.NewGetCourse(repo).Get(context.Background(), inbound.GetCourseInput{Actor: studentActor, CourseID: "course-1"})
				return err
			},
		},
		{
			name: "rename chapter",
			call: func() error {
				_, err := courseuc.NewRenameChapter(repo, newClock(testBase.Add(30*time.Minute))).RenameChapter(context.Background(), inbound.RenameChapterInput{Actor: studentActor, CourseID: "course-1", ChapterID: "chapter-1", Title: "X", ExpectedVersion: 1})
				return err
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			wantKind(t, err, customerrors.KindForbidden)
			wantCode(t, err, "author_role_required")
		})
	}
}

func TestOwnershipCheckHidesAnotherAuthorsCourse(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 1)

	get := courseuc.NewGetCourse(repo)
	_, err := get.Get(context.Background(), inbound.GetCourseInput{Actor: otherAuthor, CourseID: "course-1"})
	wantKind(t, err, customerrors.KindNotFound)
	wantCode(t, err, "course_not_found")

	_, err = courseuc.NewRenameChapter(repo, newClock(testBase.Add(30*time.Minute))).RenameChapter(context.Background(), inbound.RenameChapterInput{
		Actor: otherAuthor, CourseID: "course-1", ChapterID: "chapter-1", Title: "Stolen", ExpectedVersion: 1,
	})
	wantKind(t, err, customerrors.KindNotFound)
	wantCode(t, err, "course_not_found")
	if repo.updates != 0 {
		t.Fatalf("update calls = %d, want 0", repo.updates)
	}
}

func TestListCoursesReturnsOnlyOwnCourses(t *testing.T) {
	repo := newFakeRepo()
	seedCourse(t, repo, 1)

	// A second course owned by another author must not appear in the list.
	title, err := domaincourse.NewTitle("Other course")
	if err != nil {
		t.Fatalf("build title: %v", err)
	}
	summary, err := domaincourse.NewSummary("")
	if err != nil {
		t.Fatalf("build summary: %v", err)
	}
	id, err := domaincourse.NewID("course-2")
	if err != nil {
		t.Fatalf("build id: %v", err)
	}
	other, err := domaincourse.New(id, "user-3", title, summary, testBase)
	if err != nil {
		t.Fatalf("new other course: %v", err)
	}
	repo.courses["course-2"] = outbound.StoredCourse{Course: other, Version: 1}

	list, err := courseuc.NewListCourses(repo).List(context.Background(), inbound.ListCoursesInput{Actor: authorActor})
	if err != nil {
		t.Fatalf("list courses: %v", err)
	}
	if len(list.Items) != 1 || list.Items[0].ID != "course-1" {
		t.Fatalf("items = %+v, want only course-1", list.Items)
	}
	if repo.lastFilter.OwnerID != "user-1" {
		t.Fatalf("filter owner = %q, want user-1", repo.lastFilter.OwnerID)
	}
}
