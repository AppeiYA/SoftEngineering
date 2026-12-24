package lesson_test

import (
	"context"
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/seplatform/backend/internal/domain/chapter"
	domaincourse "github.com/seplatform/backend/internal/domain/course"
	domainlesson "github.com/seplatform/backend/internal/domain/lesson"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
	lessonuc "github.com/seplatform/backend/internal/usecases/lesson"
)

var testBase = time.Date(2026, time.December, 12, 10, 0, 0, 0, time.UTC)

var (
	authorActor  = inbound.Identity{UserID: "user-1", Roles: []inbound.Role{inbound.RoleStudent, inbound.RoleAuthor}}
	studentActor = inbound.Identity{UserID: "user-2", Roles: []inbound.Role{inbound.RoleStudent}}
	otherAuthor  = inbound.Identity{UserID: "user-3", Roles: []inbound.Role{inbound.RoleStudent, inbound.RoleAuthor}}
)

type fakeIDs struct{ n int }

func (g *fakeIDs) NewID(context.Context) (string, error) {
	g.n++
	return fmt.Sprintf("gen-%d", g.n), nil
}

type fakeCourseRepo struct {
	courses map[string]outbound.StoredCourse
}

func (r *fakeCourseRepo) Create(_ context.Context, c *domaincourse.Course) error {
	r.courses[c.ID().String()] = outbound.StoredCourse{Course: c, Version: 1}
	return nil
}

func (r *fakeCourseRepo) Update(_ context.Context, stored outbound.StoredCourse) error {
	current, ok := r.courses[stored.Course.ID().String()]
	if !ok {
		return outbound.ErrCourseNotFound
	}
	if current.Version != stored.Version {
		return outbound.ErrCourseConflict
	}
	r.courses[stored.Course.ID().String()] = outbound.StoredCourse{Course: stored.Course, Version: stored.Version + 1}
	return nil
}

func (r *fakeCourseRepo) FindByID(_ context.Context, id domaincourse.ID) (outbound.StoredCourse, error) {
	stored, ok := r.courses[id.String()]
	if !ok {
		return outbound.StoredCourse{}, outbound.ErrCourseNotFound
	}
	return stored, nil
}

func (r *fakeCourseRepo) List(_ context.Context, _ outbound.CourseFilter) ([]outbound.StoredCourse, int, error) {
	return nil, 0, nil
}

type fakeLessonRepo struct {
	lessons   map[string]outbound.StoredLesson
	courseOf  map[string]string
	creates   int
	updates   int
	createErr error
	updateErr error
	findErr   error
	listErr   error
}

func newFakeLessonRepo() *fakeLessonRepo {
	return &fakeLessonRepo{lessons: make(map[string]outbound.StoredLesson)}
}

func (r *fakeLessonRepo) Create(_ context.Context, l *domainlesson.Lesson) error {
	if r.createErr != nil {
		return r.createErr
	}
	r.creates++
	r.lessons[l.ID().String()] = outbound.StoredLesson{Lesson: l, Version: 1, CourseID: r.courseOf[l.ChapterID().String()]}
	return nil
}

func (r *fakeLessonRepo) Update(_ context.Context, stored outbound.StoredLesson) error {
	if r.updateErr != nil {
		return r.updateErr
	}
	key := stored.Lesson.ID().String()
	current, ok := r.lessons[key]
	if !ok {
		return outbound.ErrLessonNotFound
	}
	if current.Version != stored.Version {
		return outbound.ErrLessonConflict
	}
	r.updates++
	stored.Version = current.Version + 1
	stored.CourseID = current.CourseID
	r.lessons[key] = stored
	return nil
}

func (r *fakeLessonRepo) FindByID(_ context.Context, id domainlesson.ID) (outbound.StoredLesson, error) {
	if r.findErr != nil {
		return outbound.StoredLesson{}, r.findErr
	}
	stored, ok := r.lessons[id.String()]
	if !ok {
		return outbound.StoredLesson{}, outbound.ErrLessonNotFound
	}
	return stored, nil
}

func (r *fakeLessonRepo) ListByChapter(_ context.Context, chapterID domainlesson.ChapterID, filter outbound.LessonFilter) ([]*domainlesson.Lesson, int, error) {
	if r.listErr != nil {
		return nil, 0, r.listErr
	}
	all := r.matching(func(s outbound.StoredLesson) bool { return s.Lesson.ChapterID() == chapterID })
	page, total, err := pageOf(all, filter)
	if err != nil {
		return nil, 0, err
	}
	out := make([]*domainlesson.Lesson, 0, len(page))
	for _, stored := range page {
		out = append(out, stored.Lesson)
	}
	return out, total, nil
}

func (r *fakeLessonRepo) ListByCourseChapter(_ context.Context, courseID string, chapterID domainlesson.ChapterID, filter outbound.LessonFilter) ([]outbound.StoredLesson, int, error) {
	if r.listErr != nil {
		return nil, 0, r.listErr
	}
	all := r.matching(func(s outbound.StoredLesson) bool {
		return s.CourseID == courseID && s.Lesson.ChapterID() == chapterID
	})
	return pageOf(all, filter)
}

func (r *fakeLessonRepo) matching(keep func(outbound.StoredLesson) bool) []outbound.StoredLesson {
	out := make([]outbound.StoredLesson, 0, len(r.lessons))
	for _, stored := range r.lessons {
		if keep(stored) {
			out = append(out, stored)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Lesson.Position().Int() != out[j].Lesson.Position().Int() {
			return out[i].Lesson.Position().Int() < out[j].Lesson.Position().Int()
		}
		return out[i].Lesson.ID().String() < out[j].Lesson.ID().String()
	})
	return out
}

func pageOf[T any](items []T, filter outbound.LessonFilter) ([]T, int, error) {
	if filter.Limit < 1 {
		return nil, 0, fmt.Errorf("limit must be positive")
	}
	total := len(items)
	start := filter.Offset
	if start > total {
		start = total
	}
	end := start + filter.Limit
	if end > total {
		end = total
	}
	return items[start:end], total, nil
}

// fakePublishedReader mimics the published-only port over the fake lesson
// store: it returns only lessons that have a current published version.
type fakePublishedReader struct {
	repo *fakeLessonRepo
}

func (r *fakePublishedReader) publishedOnly(keep func(outbound.StoredLesson) bool) []outbound.StoredLesson {
	out := make([]outbound.StoredLesson, 0)
	for _, stored := range r.repo.lessons {
		if _, ok := stored.Lesson.CurrentPublishedVersion(); !ok {
			continue
		}
		if keep(stored) {
			out = append(out, stored)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Lesson.Position().Int() < out[j].Lesson.Position().Int()
	})
	return out
}

func (r *fakePublishedReader) ListPublishedByChapter(_ context.Context, courseID string, chapterID domainlesson.ChapterID, filter outbound.LessonFilter) ([]outbound.StoredLesson, int, error) {
	items := r.publishedOnly(func(s outbound.StoredLesson) bool {
		return s.CourseID == courseID && s.Lesson.ChapterID() == chapterID
	})
	return pageOf(items, filter)
}

func (r *fakePublishedReader) FindPublishedByID(_ context.Context, id domainlesson.ID) (outbound.StoredLesson, error) {
	stored, ok := r.repo.lessons[id.String()]
	if !ok {
		return outbound.StoredLesson{}, outbound.ErrLessonNotFound
	}
	if _, ok := stored.Lesson.CurrentPublishedVersion(); !ok {
		return outbound.StoredLesson{}, outbound.ErrLessonNotFound
	}
	return stored, nil
}

func newFixture(t *testing.T) (*lessonuc.Author, *fakeLessonRepo, *fakeCourseRepo, *lessonuc.PublicReader) {
	t.Helper()
	now := testBase

	courseID, err := domaincourse.NewID("course-1")
	if err != nil {
		t.Fatal(err)
	}
	title, _ := domaincourse.NewTitle("Course One")
	summary, _ := domaincourse.NewSummary("Summary")
	c, err := domaincourse.New(courseID, "user-1", title, summary, now)
	if err != nil {
		t.Fatal(err)
	}
	chapterID, _ := chapter.NewID("chapter-1")
	titleCh, _ := chapter.NewTitle("Chapter One")
	if _, err := c.AddChapter(chapterID, titleCh, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}

	courses := &fakeCourseRepo{courses: map[string]outbound.StoredCourse{"course-1": {Course: c, Version: 1}}}
	lessons := newFakeLessonRepo()
	lessons.courseOf = map[string]string{"chapter-1": "course-1"}

	counter := 0
	clock := func() time.Time {
		counter++
		return testBase.Add(time.Duration(counter) * time.Hour)
	}
	author := lessonuc.NewAuthor(lessons, courses, &fakeIDs{}, clock)
	reader := lessonuc.NewPublicReader(&fakePublishedReader{repo: lessons})
	return author, lessons, courses, reader
}

func wantCode(t *testing.T, err error, kind customerrors.Kind, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error %s (%s), got nil", code, kind)
	}
	if customerrors.KindOf(err) != kind || customerrors.CodeOf(err) != code {
		t.Fatalf("error = %s (%s), want %s (%s)", customerrors.CodeOf(err), customerrors.KindOf(err), code, kind)
	}
}

func int64p(v int64) *int64 { return &v }
func strp(v string) *string { return &v }

func createDraftLesson(t *testing.T, author *lessonuc.Author) inbound.LessonDetailView {
	t.Helper()
	view, err := author.Create(context.Background(), inbound.CreateLessonInput{
		Actor: authorActor, CourseID: "course-1", ChapterID: "chapter-1",
		Title: "Interfaces", Introduction: "Intro",
	})
	if err != nil {
		t.Fatalf("create lesson: %v", err)
	}
	return view
}

func TestAuthorCreateAccessRules(t *testing.T) {
	ctx := context.Background()
	author, lessons, _, _ := newFixture(t)

	_, err := author.Create(ctx, inbound.CreateLessonInput{Actor: studentActor, CourseID: "course-1", ChapterID: "chapter-1", Title: "T"})
	wantCode(t, err, customerrors.KindForbidden, "author_role_required")

	_, err = author.Create(ctx, inbound.CreateLessonInput{Actor: inbound.Identity{}, CourseID: "course-1", ChapterID: "chapter-1", Title: "T"})
	wantCode(t, err, customerrors.KindUnauthorized, "authentication_required")

	_, err = author.Create(ctx, inbound.CreateLessonInput{Actor: otherAuthor, CourseID: "course-1", ChapterID: "chapter-1", Title: "T"})
	wantCode(t, err, customerrors.KindNotFound, "course_not_found")

	_, err = author.Create(ctx, inbound.CreateLessonInput{Actor: authorActor, CourseID: "course-1", ChapterID: "chapter-missing", Title: "T"})
	wantCode(t, err, customerrors.KindNotFound, "chapter_not_found")

	first := createDraftLesson(t, author)
	if first.Version != 1 || first.CourseID != "course-1" || first.ChapterID != "chapter-1" || first.Position != 1 {
		t.Fatalf("first lesson = %+v, want version 1, course-1, chapter-1, position 1", first)
	}
	if first.CurrentPublishedVersion != nil || len(first.Versions) != 1 || first.Versions[0].Status != "draft" {
		t.Fatalf("first lesson versions = %+v, want one draft version and no published version", first.Versions)
	}
	second := createDraftLesson(t, author)
	if second.Position != 2 {
		t.Fatalf("second position = %d, want 2", second.Position)
	}
	if lessons.creates != 2 {
		t.Fatalf("creates = %d, want 2", lessons.creates)
	}
}

func TestAuthorHidesOtherAuthorsLessons(t *testing.T) {
	ctx := context.Background()
	author, _, _, _ := newFixture(t)
	view := createDraftLesson(t, author)

	_, err := author.Get(ctx, inbound.GetLessonInput{Actor: otherAuthor, LessonID: view.ID})
	wantCode(t, err, customerrors.KindNotFound, "lesson_not_found")
	_, err = author.Get(ctx, inbound.GetLessonInput{Actor: studentActor, LessonID: view.ID})
	wantCode(t, err, customerrors.KindForbidden, "author_role_required")
	_, err = author.Get(ctx, inbound.GetLessonInput{Actor: authorActor, LessonID: "no-such-lesson"})
	wantCode(t, err, customerrors.KindNotFound, "lesson_not_found")

	_, err = author.ListByChapter(ctx, inbound.ListLessonsByChapterInput{Actor: otherAuthor, CourseID: "course-1", ChapterID: "chapter-1"})
	wantCode(t, err, customerrors.KindNotFound, "course_not_found")
}

func TestAuthorContentEditingAndStaleVersion(t *testing.T) {
	ctx := context.Background()
	author, rules, _, _ := newFixture(t)
	view := createDraftLesson(t, author)

	// A stale aggregate version is refused before any domain change.
	_, err := author.UpdateDraftContent(ctx, inbound.UpdateLessonDraftContentInput{
		Actor: authorActor, LessonID: view.ID, TargetVersion: 1, Title: strp("Changed"), ExpectedVersion: 2,
	})
	wantCode(t, err, customerrors.KindConflict, "lesson_conflict")

	// A missing expected version is refused by the use case.
	_, err = author.UpdateDraftContent(ctx, inbound.UpdateLessonDraftContentInput{
		Actor: authorActor, LessonID: view.ID, TargetVersion: 1, Title: strp("Changed"),
	})
	wantCode(t, err, customerrors.KindInvalid, "version_required")

	// A bad target version number is refused.
	_, err = author.UpdateDraftContent(ctx, inbound.UpdateLessonDraftContentInput{
		Actor: authorActor, LessonID: view.ID, TargetVersion: 0, Title: strp("Changed"), ExpectedVersion: 1,
	})
	wantCode(t, err, customerrors.KindInvalid, "lesson_version_number_invalid")

	// Content edit: a nil field keeps the current value.
	view, err = author.UpdateDraftContent(ctx, inbound.UpdateLessonDraftContentInput{
		Actor: authorActor, LessonID: view.ID, TargetVersion: 1, Title: strp("Interfaces v1"), ExpectedVersion: view.Version,
	})
	if err != nil {
		t.Fatalf("update content: %v", err)
	}
	if view.Version != 2 || view.Versions[0].Title != "Interfaces v1" || view.Versions[0].Introduction != "Intro" {
		t.Fatalf("view = %+v, want version 2 with new title and kept intro", view)
	}

	// Objectives.
	view, err = author.AddObjective(ctx, inbound.AddLessonObjectiveInput{
		Actor: authorActor, LessonID: view.ID, TargetVersion: 1, Description: "Name the parts", Level: "remember", ExpectedVersion: view.Version,
	})
	if err != nil {
		t.Fatalf("add objective: %v", err)
	}
	if len(view.Versions[0].Objectives) != 1 {
		t.Fatalf("objectives = %d, want 1", len(view.Versions[0].Objectives))
	}
	objectiveID := view.Versions[0].Objectives[0].ID
	view, err = author.UpdateObjective(ctx, inbound.UpdateLessonObjectiveInput{
		Actor: authorActor, LessonID: view.ID, TargetVersion: 1, ObjectiveID: objectiveID, Description: "Explain the parts", Level: "understand", ExpectedVersion: view.Version,
	})
	if err != nil {
		t.Fatalf("update objective: %v", err)
	}
	if view.Versions[0].Objectives[0].Description != "Explain the parts" || view.Versions[0].Objectives[0].Level != "understand" {
		t.Fatalf("objective = %+v, want updated values", view.Versions[0].Objectives[0])
	}
	view, err = author.RemoveObjective(ctx, inbound.RemoveLessonObjectiveInput{
		Actor: authorActor, LessonID: view.ID, TargetVersion: 1, ObjectiveID: objectiveID, ExpectedVersion: view.Version,
	})
	if err != nil {
		t.Fatalf("remove objective: %v", err)
	}
	if len(view.Versions[0].Objectives) != 0 {
		t.Fatalf("objectives = %d, want 0", len(view.Versions[0].Objectives))
	}

	// Sections and blocks.
	view, err = author.AddSection(ctx, inbound.AddLessonSectionInput{Actor: authorActor, LessonID: view.ID, TargetVersion: 1, Title: "First", ExpectedVersion: view.Version})
	if err != nil {
		t.Fatalf("add section 1: %v", err)
	}
	view, err = author.AddSection(ctx, inbound.AddLessonSectionInput{Actor: authorActor, LessonID: view.ID, TargetVersion: 1, Title: "Second", ExpectedVersion: view.Version})
	if err != nil {
		t.Fatalf("add section 2: %v", err)
	}
	sec1 := view.Versions[0].Sections[0].ID
	sec2 := view.Versions[0].Sections[1].ID
	view, err = author.MoveSection(ctx, inbound.MoveLessonSectionInput{Actor: authorActor, LessonID: view.ID, TargetVersion: 1, SectionID: sec2, Position: 1, ExpectedVersion: view.Version})
	if err != nil {
		t.Fatalf("move section: %v", err)
	}
	if view.Versions[0].Sections[0].ID != sec2 {
		t.Fatalf("first section = %q, want the moved section %q", view.Versions[0].Sections[0].ID, sec2)
	}
	view, err = author.RenameSection(ctx, inbound.RenameLessonSectionInput{Actor: authorActor, LessonID: view.ID, TargetVersion: 1, SectionID: sec2, Title: "Second renamed", ExpectedVersion: view.Version})
	if err != nil {
		t.Fatalf("rename section: %v", err)
	}
	if view.Versions[0].Sections[0].Title != "Second renamed" {
		t.Fatalf("section title = %q", view.Versions[0].Sections[0].Title)
	}

	view, err = author.AddBlock(ctx, inbound.AddLessonBlockInput{
		Actor: authorActor, LessonID: view.ID, TargetVersion: 1, SectionID: sec2, BlockType: "text", Content: "Hello",
		ExpectedVersion: view.Version,
	})
	if err != nil {
		t.Fatalf("add block: %v", err)
	}
	blockID := view.Versions[0].Sections[0].Blocks[0].ID
	view, err = author.UpdateBlock(ctx, inbound.UpdateLessonBlockInput{
		Actor: authorActor, LessonID: view.ID, TargetVersion: 1, SectionID: sec2, BlockID: blockID, BlockType: "code", Content: "fmt.Println()",
		Metadata: inbound.LessonBlockMetadataInput{Language: "go", Caption: "Cap", AltText: "Alt", Format: "snippet"}, ExpectedVersion: view.Version,
	})
	if err != nil {
		t.Fatalf("update block: %v", err)
	}
	block := view.Versions[0].Sections[0].Blocks[0]
	if block.Type != "code" || block.Content != "fmt.Println()" || block.Metadata.Language != "go" || block.Metadata.Caption != "Cap" || block.Metadata.AltText != "Alt" || block.Metadata.Format != "snippet" {
		t.Fatalf("block = %+v, want updated block", block)
	}
	view, err = author.RemoveBlock(ctx, inbound.RemoveLessonBlockInput{
		Actor: authorActor, LessonID: view.ID, TargetVersion: 1, SectionID: sec2, BlockID: blockID, ExpectedVersion: view.Version,
	})
	if err != nil {
		t.Fatalf("remove block: %v", err)
	}
	if len(view.Versions[0].Sections[0].Blocks) != 0 {
		t.Fatalf("blocks = %d, want 0", len(view.Versions[0].Sections[0].Blocks))
	}
	view, err = author.RemoveSection(ctx, inbound.RemoveLessonSectionInput{Actor: authorActor, LessonID: view.ID, TargetVersion: 1, SectionID: sec1, ExpectedVersion: view.Version})
	if err != nil {
		t.Fatalf("remove section: %v", err)
	}
	if len(view.Versions[0].Sections) != 1 {
		t.Fatalf("sections = %d, want 1", len(view.Versions[0].Sections))
	}

	// A save that loses a race returns a conflict to the caller.
	rules.updateErr = outbound.ErrLessonConflict
	_, err = author.AddSection(ctx, inbound.AddLessonSectionInput{Actor: authorActor, LessonID: view.ID, TargetVersion: 1, Title: "Third", ExpectedVersion: view.Version})
	wantCode(t, err, customerrors.KindConflict, "lesson_conflict")
	rules.updateErr = nil
}

func mustLessonID(t *testing.T, raw string) domainlesson.ID {
	t.Helper()
	id, err := domainlesson.NewID(raw)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
