package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/seplatform/backend/internal/adapters/outbound/postgres"
	domainlesson "github.com/seplatform/backend/internal/domain/lesson"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// seedLesson stores one lesson in the given course chapter. When publish is
// true, version 1 is taken through review and published; otherwise the lesson
// keeps its draft version only.
func seedLesson(t *testing.T, repo *postgres.LessonRepository, lessonID, courseID, chapterID string, position int, publish bool) {
	t.Helper()
	ctx := context.Background()
	at := testBase.Add(time.Minute)

	l := newLessonAggregate(t, lessonID, chapterID, position, testBase)
	addReadyDraftContent(t, l, 1, at)
	if publish {
		publishVersion(t, l, 1, at.Add(time.Minute))
	}
	if err := repo.Create(ctx, l); err != nil {
		t.Fatalf("create lesson %q: %v", lessonID, err)
	}
}

func seedPublishedCourseRow(t *testing.T, repo *postgres.CourseRepository, courseID string, chapters int, publish bool) {
	t.Helper()
	ctx := context.Background()
	c := newCourse(t, courseID, chapters, testBase)
	if err := repo.Create(ctx, c); err != nil {
		t.Fatalf("create course %q: %v", courseID, err)
	}
	stored, err := repo.FindByID(ctx, c.ID())
	if err != nil {
		t.Fatalf("load course %q: %v", courseID, err)
	}
	publishAll(t, stored.Course)
	if !publish {
		if err := stored.Course.Unpublish(stored.Course.UpdatedAt().Add(time.Minute)); err != nil {
			t.Fatalf("unpublish course %q: %v", courseID, err)
		}
	}
	if err := repo.Update(ctx, stored); err != nil {
		t.Fatalf("save course %q: %v", courseID, err)
	}
}

func TestLessonRepositoryListByCourseChapterScopesBothIDs(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	repo := postgres.NewLessonRepository(pool)
	courseRepo := postgres.NewCourseRepository(pool)

	seedCourse(t, courseRepo, "course-a", 2)
	seedCourse(t, courseRepo, "course-b", 1)

	seedLesson(t, repo, "lesson-a1", "course-a", "course-a-ch-1", 1, false)
	seedLesson(t, repo, "lesson-a2", "course-a", "course-a-ch-1", 2, false)
	seedLesson(t, repo, "lesson-a3", "course-a", "course-a-ch-2", 1, false)
	seedLesson(t, repo, "lesson-b1", "course-b", "course-b-ch-1", 1, false)

	items, total, err := repo.ListByCourseChapter(ctx, "course-a", mustLessonChapterID(t, "course-a-ch-1"), outbound.LessonFilter{Limit: 10})
	if err != nil {
		t.Fatalf("list lessons: %v", err)
	}
	if total != 2 || len(items) != 2 {
		t.Fatalf("total/items = %d/%d, want 2/2", total, len(items))
	}
	if items[0].Lesson.ID().String() != "lesson-a1" || items[1].Lesson.ID().String() != "lesson-a2" {
		t.Fatalf("order = %q, %q, want lesson-a1, lesson-a2", items[0].Lesson.ID().String(), items[1].Lesson.ID().String())
	}
	for _, item := range items {
		if item.CourseID != "course-a" {
			t.Fatalf("course ID = %q, want course-a", item.CourseID)
		}
		if item.Version != 1 {
			t.Fatalf("version = %d, want 1", item.Version)
		}
	}

	page, total, err := repo.ListByCourseChapter(ctx, "course-a", mustLessonChapterID(t, "course-a-ch-1"), outbound.LessonFilter{Limit: 1, Offset: 1})
	if err != nil {
		t.Fatalf("list second page: %v", err)
	}
	if total != 2 || len(page) != 1 || page[0].Lesson.ID().String() != "lesson-a2" {
		t.Fatalf("second page = %d items of %d, want lesson-a2", len(page), total)
	}

	other, total, err := repo.ListByCourseChapter(ctx, "course-b", mustLessonChapterID(t, "course-b-ch-1"), outbound.LessonFilter{Limit: 10})
	if err != nil {
		t.Fatalf("list course-b lessons: %v", err)
	}
	if total != 1 || len(other) != 1 || other[0].Lesson.ID().String() != "lesson-b1" {
		t.Fatalf("course-b = %+v, want only lesson-b1", other)
	}

	none, total, err := repo.ListByCourseChapter(ctx, "course-b", mustLessonChapterID(t, "course-a-ch-1"), outbound.LessonFilter{Limit: 10})
	if err != nil {
		t.Fatalf("list crossed IDs: %v", err)
	}
	if total != 0 || len(none) != 0 {
		t.Fatalf("crossed course/chapter IDs returned %d items (total %d), want 0", len(none), total)
	}

	found, err := repo.FindByID(ctx, mustLessonID(t, "lesson-a1"))
	if err != nil {
		t.Fatalf("find lesson: %v", err)
	}
	if found.CourseID != "course-a" {
		t.Fatalf("FindByID course ID = %q, want course-a", found.CourseID)
	}
}

func TestPublishedLessonRepositoryReturnsOnlyPublishedLessons(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	courseRepo := postgres.NewCourseRepository(pool)
	lessonRepo := postgres.NewLessonRepository(pool)
	reader := postgres.NewPublishedLessonRepository(pool)

	seedPublishedCourseRow(t, courseRepo, "course-open", 2, true)
	seedPublishedCourseRow(t, courseRepo, "course-hidden", 1, false)

	// Visible: published version in a published chapter and course.
	seedLesson(t, lessonRepo, "lesson-visible", "course-open", "course-open-ch-1", 1, true)
	// Hidden: draft only.
	seedLesson(t, lessonRepo, "lesson-draft", "course-open", "course-open-ch-1", 2, false)
	// Hidden: the lesson is published, but its course is a draft.
	seedLesson(t, lessonRepo, "lesson-in-draft-course", "course-hidden", "course-hidden-ch-1", 1, true)
	// Visible in chapter 2.
	seedLesson(t, lessonRepo, "lesson-chapter-2", "course-open", "course-open-ch-2", 1, true)

	items, total, err := reader.ListPublishedByChapter(ctx, "course-open", mustLessonChapterID(t, "course-open-ch-1"), outbound.LessonFilter{Limit: 10})
	if err != nil {
		t.Fatalf("list published lessons: %v", err)
	}
	if total != 1 || len(items) != 1 {
		t.Fatalf("total/items = %d/%d, want 1/1 (the draft must not be listed)", total, len(items))
	}
	if items[0].Lesson.ID().String() != "lesson-visible" {
		t.Fatalf("listed lesson = %q, want lesson-visible", items[0].Lesson.ID().String())
	}
	if items[0].CourseID != "course-open" {
		t.Fatalf("course ID = %q, want course-open", items[0].CourseID)
	}

	got, err := reader.FindPublishedByID(ctx, mustLessonID(t, "lesson-visible"))
	if err != nil {
		t.Fatalf("find published lesson: %v", err)
	}
	current, ok := got.Lesson.CurrentPublishedVersion()
	if !ok || current.Number().Int() != 1 {
		t.Fatalf("current published version = %v ok=%v, want version 1", current.Number().Int(), ok)
	}

	for _, hiddenID := range []string{"lesson-draft", "lesson-in-draft-course", "lesson-missing"} {
		if _, err := reader.FindPublishedByID(ctx, mustLessonID(t, hiddenID)); !errors.Is(err, outbound.ErrLessonNotFound) {
			t.Fatalf("lookup %q error = %v, want ErrLessonNotFound", hiddenID, err)
		}
	}

	draftCourseItems, total, err := reader.ListPublishedByChapter(ctx, "course-hidden", mustLessonChapterID(t, "course-hidden-ch-1"), outbound.LessonFilter{Limit: 10})
	if err != nil {
		t.Fatalf("list draft course lessons: %v", err)
	}
	if total != 0 || len(draftCourseItems) != 0 {
		t.Fatalf("draft course list = %d items (total %d), want 0", len(draftCourseItems), total)
	}

	// A new draft on the visible lesson stays private; the published version
	// is still version 1.
	stored, err := lessonRepo.FindByID(ctx, mustLessonID(t, "lesson-visible"))
	if err != nil {
		t.Fatalf("load visible lesson: %v", err)
	}
	if _, err := stored.Lesson.CreateDraftFromPublishedVersion(testBase.Add(time.Hour)); err != nil {
		t.Fatalf("create draft from published: %v", err)
	}
	if err := lessonRepo.Update(ctx, stored); err != nil {
		t.Fatalf("save visible lesson with new draft: %v", err)
	}

	got, err = reader.FindPublishedByID(ctx, mustLessonID(t, "lesson-visible"))
	if err != nil {
		t.Fatalf("find published lesson after new draft: %v", err)
	}
	if current, ok := got.Lesson.CurrentPublishedVersion(); !ok || current.Number().Int() != 1 {
		t.Fatalf("published version after new draft = %v ok=%v, want 1", current.Number().Int(), ok)
	}
	if len(got.Lesson.Versions()) != 2 {
		t.Fatalf("versions = %d, want 2 (v1 published and v2 draft)", len(got.Lesson.Versions()))
	}
	v2, err := got.Lesson.Version(mustVersionNumber(t, 2))
	if err != nil || v2.Status() != domainlesson.VersionDraft {
		t.Fatalf("v2 status = %v error=%v, want draft", v2.Status(), err)
	}

	// Unpublishing the course hides its lessons at once.
	storedCourse, err := courseRepo.FindByID(ctx, mustCourseID(t, "course-open"))
	if err != nil {
		t.Fatalf("load course: %v", err)
	}
	if err := storedCourse.Course.Unpublish(testBase.Add(2 * time.Hour)); err != nil {
		t.Fatalf("unpublish course: %v", err)
	}
	if err := courseRepo.Update(ctx, storedCourse); err != nil {
		t.Fatalf("save unpublished course: %v", err)
	}
	if _, err := reader.FindPublishedByID(ctx, mustLessonID(t, "lesson-visible")); !errors.Is(err, outbound.ErrLessonNotFound) {
		t.Fatalf("lookup after course unpublish error = %v, want ErrLessonNotFound", err)
	}
}
