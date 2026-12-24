package integration_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/seplatform/backend/internal/adapters/outbound/postgres"
	"github.com/seplatform/backend/internal/domain/chapter"
	domaincourse "github.com/seplatform/backend/internal/domain/course"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

// These tests run against a real PostgreSQL container started by TestMain.

var testBase = time.Date(2026, time.December, 12, 10, 0, 0, 0, time.UTC)

func testDB(t *testing.T) (*postgres.CourseRepository, *pgxpool.Pool) {
	t.Helper()
	pool := newTestPool(t)
	return postgres.NewCourseRepository(pool), pool
}

func mustCourseID(t *testing.T, raw string) domaincourse.ID {
	t.Helper()
	id, err := domaincourse.NewID(raw)
	if err != nil {
		t.Fatalf("build course id %q: %v", raw, err)
	}
	return id
}

// newCourse builds a draft course owned by the default test owner with the
// given number of draft chapters.
func newCourse(t *testing.T, rawID string, chapters int, createdAt time.Time) *domaincourse.Course {
	t.Helper()
	return newCourseOwnedBy(t, rawID, testOwnerID, chapters, createdAt)
}

// newCourseOwnedBy builds a draft course for one owner with the given number
// of draft chapters.
func newCourseOwnedBy(t *testing.T, rawID, ownerID string, chapters int, createdAt time.Time) *domaincourse.Course {
	t.Helper()

	title, err := domaincourse.NewTitle("Course " + rawID)
	if err != nil {
		t.Fatalf("build title: %v", err)
	}
	summary, err := domaincourse.NewSummary("Summary of " + rawID)
	if err != nil {
		t.Fatalf("build summary: %v", err)
	}

	c, err := domaincourse.New(mustCourseID(t, rawID), ownerID, title, summary, createdAt)
	if err != nil {
		t.Fatalf("new course: %v", err)
	}

	at := createdAt
	for i := 1; i <= chapters; i++ {
		at = at.Add(time.Minute)
		chTitle, err := chapter.NewTitle(fmt.Sprintf("Chapter %d", i))
		if err != nil {
			t.Fatalf("build chapter title: %v", err)
		}
		chID, err := chapter.NewID(fmt.Sprintf("%s-ch-%d", rawID, i))
		if err != nil {
			t.Fatalf("build chapter id: %v", err)
		}
		if _, err := c.AddChapter(chID, chTitle, at); err != nil {
			t.Fatalf("add chapter %d: %v", i, err)
		}
	}
	return c
}

func publishAll(t *testing.T, c *domaincourse.Course) {
	t.Helper()

	at := c.UpdatedAt()
	for _, ch := range c.Chapters() {
		at = at.Add(time.Minute)
		if err := c.PublishChapter(ch.ID(), at); err != nil {
			t.Fatalf("publish chapter: %v", err)
		}
	}
	at = at.Add(time.Minute)
	if err := c.Publish(at); err != nil {
		t.Fatalf("publish course: %v", err)
	}
}

func mustChapterID(t *testing.T, raw string) chapter.ID {
	t.Helper()
	id, err := chapter.NewID(raw)
	if err != nil {
		t.Fatalf("build chapter id %q: %v", raw, err)
	}
	return id
}

func pgCode(t *testing.T, err error) string {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("error is not a PostgreSQL error: %v", err)
	}
	return pgErr.Code
}

func TestCourseRepositoryCreateAndFind(t *testing.T) {
	repo, _ := testDB(t)
	ctx := context.Background()

	want := newCourse(t, "course-a", 3, testBase)
	if err := repo.Create(ctx, want); err != nil {
		t.Fatalf("create course: %v", err)
	}

	stored, err := repo.FindByID(ctx, want.ID())
	if err != nil {
		t.Fatalf("find course: %v", err)
	}
	if stored.Version != 1 {
		t.Fatalf("version = %d, want 1", stored.Version)
	}

	got := stored.Course
	if got.OwnerID() != testOwnerID || !got.IsOwnedBy(testOwnerID) {
		t.Fatalf("owner = %q, want %q", got.OwnerID(), testOwnerID)
	}
	if got.Title().String() != want.Title().String() {
		t.Fatalf("title = %q, want %q", got.Title().String(), want.Title().String())
	}
	if got.Summary().String() != want.Summary().String() {
		t.Fatalf("summary = %q, want %q", got.Summary().String(), want.Summary().String())
	}
	if got.Status() != domaincourse.StatusDraft {
		t.Fatalf("status = %q, want draft", got.Status())
	}
	if !got.CreatedAt().Equal(want.CreatedAt()) || !got.UpdatedAt().Equal(want.UpdatedAt()) {
		t.Fatalf("times = %s/%s, want %s/%s", got.CreatedAt(), got.UpdatedAt(), want.CreatedAt(), want.UpdatedAt())
	}
	if got.ChapterCount() != 3 {
		t.Fatalf("chapters = %d, want 3", got.ChapterCount())
	}

	chapters := got.Chapters()
	for i, ch := range chapters {
		if ch.Position().Int() != i+1 {
			t.Fatalf("chapter %d has position %d, want %d", i, ch.Position().Int(), i+1)
		}
		if ch.ID().String() != fmt.Sprintf("course-a-ch-%d", i+1) {
			t.Fatalf("chapter %d is %q, want course-a-ch-%d", i, ch.ID().String(), i+1)
		}
		if ch.Status() != chapter.StatusDraft {
			t.Fatalf("chapter %d status = %q, want draft", i, ch.Status())
		}
		if !ch.UpdatedAt().Equal(want.Chapters()[i].UpdatedAt()) {
			t.Fatalf("chapter %d updated at %s, want %s", i, ch.UpdatedAt(), want.Chapters()[i].UpdatedAt())
		}
	}
}

func TestCourseRepositoryFindMissingCourse(t *testing.T) {
	repo, _ := testDB(t)

	_, err := repo.FindByID(context.Background(), mustCourseID(t, "missing"))
	if !errors.Is(err, outbound.ErrCourseNotFound) {
		t.Fatalf("error = %v, want ErrCourseNotFound", err)
	}
}

func TestCourseRepositoryUpdateReplacesChaptersAndBumpsVersion(t *testing.T) {
	repo, _ := testDB(t)
	ctx := context.Background()

	if err := repo.Create(ctx, newCourse(t, "course-b", 2, testBase)); err != nil {
		t.Fatalf("create course: %v", err)
	}

	stored, err := repo.FindByID(ctx, mustCourseID(t, "course-b"))
	if err != nil {
		t.Fatalf("find course: %v", err)
	}

	c := stored.Course
	newTitle, err := domaincourse.NewTitle("Renamed course")
	if err != nil {
		t.Fatalf("build title: %v", err)
	}
	if err := c.Rename(newTitle, testBase.Add(2*time.Hour)); err != nil {
		t.Fatalf("rename course: %v", err)
	}

	first, err := chapter.NewPosition(1)
	if err != nil {
		t.Fatalf("build position: %v", err)
	}
	if err := c.MoveChapter(mustChapterID(t, "course-b-ch-2"), first, testBase.Add(2*time.Hour)); err != nil {
		t.Fatalf("move chapter: %v", err)
	}

	extraTitle, err := chapter.NewTitle("Chapter 3")
	if err != nil {
		t.Fatalf("build chapter title: %v", err)
	}
	if _, err := c.AddChapter(mustChapterID(t, "course-b-ch-3"), extraTitle, testBase.Add(3*time.Hour)); err != nil {
		t.Fatalf("add chapter: %v", err)
	}

	if err := repo.Update(ctx, stored); err != nil {
		t.Fatalf("update course: %v", err)
	}

	reloaded, err := repo.FindByID(ctx, mustCourseID(t, "course-b"))
	if err != nil {
		t.Fatalf("find course again: %v", err)
	}
	if reloaded.Version != 2 {
		t.Fatalf("version = %d, want 2", reloaded.Version)
	}
	if reloaded.Course.Title().String() != "Renamed course" {
		t.Fatalf("title = %q, want Renamed course", reloaded.Course.Title().String())
	}

	order := []string{"course-b-ch-2", "course-b-ch-1", "course-b-ch-3"}
	chapters := reloaded.Course.Chapters()
	if len(chapters) != len(order) {
		t.Fatalf("chapters = %d, want %d", len(chapters), len(order))
	}
	for i, id := range order {
		if chapters[i].ID().String() != id {
			t.Fatalf("chapter %d = %q, want %q", i, chapters[i].ID().String(), id)
		}
		if chapters[i].Position().Int() != i+1 {
			t.Fatalf("chapter %d position = %d, want %d", i, chapters[i].Position().Int(), i+1)
		}
	}
}

// insertLessonInChapter stores one lesson that points at a stored chapter,
// so the chapter foreign key protects it the same way a real lesson does.
func insertLessonInChapter(t *testing.T, pool *pgxpool.Pool, lessonID, courseID, chapterID string, at time.Time) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO lessons (id, course_id, chapter_id, position, created_at, updated_at)
		VALUES ($1, $2, $3, 1, $4, $4)`,
		lessonID, courseID, chapterID, at,
	)
	if err != nil {
		t.Fatalf("insert lesson %q: %v", lessonID, err)
	}
}

func TestCourseRepositoryUpdateKeepsChaptersThatHaveLessons(t *testing.T) {
	repo, pool := testDB(t)
	ctx := context.Background()

	if err := repo.Create(ctx, newCourse(t, "course-lesson", 3, testBase)); err != nil {
		t.Fatalf("create course: %v", err)
	}
	insertLessonInChapter(t, pool, "lesson-1", "course-lesson", "course-lesson-ch-1", testBase.Add(time.Hour))
	insertLessonInChapter(t, pool, "lesson-2", "course-lesson", "course-lesson-ch-2", testBase.Add(time.Hour))

	stored, err := repo.FindByID(ctx, mustCourseID(t, "course-lesson"))
	if err != nil {
		t.Fatalf("find course: %v", err)
	}
	c := stored.Course
	at := testBase.Add(2 * time.Hour)

	// Rename a chapter that has lessons.
	renamed, err := chapter.NewTitle("Renamed chapter")
	if err != nil {
		t.Fatalf("build title: %v", err)
	}
	if err := c.RenameChapter(mustChapterID(t, "course-lesson-ch-1"), renamed, at); err != nil {
		t.Fatalf("rename chapter: %v", err)
	}

	// Move chapters with lessons present.
	first, err := chapter.NewPosition(1)
	if err != nil {
		t.Fatalf("build position: %v", err)
	}
	if err := c.MoveChapter(mustChapterID(t, "course-lesson-ch-3"), first, at); err != nil {
		t.Fatalf("move chapter: %v", err)
	}

	// Add a chapter next to chapters with lessons, then remove the chapter
	// that has no lessons.
	added, err := chapter.NewTitle("Chapter 4")
	if err != nil {
		t.Fatalf("build chapter title: %v", err)
	}
	if _, err := c.AddChapter(mustChapterID(t, "course-lesson-ch-4"), added, at); err != nil {
		t.Fatalf("add chapter: %v", err)
	}
	if err := c.RemoveChapter(mustChapterID(t, "course-lesson-ch-3"), at); err != nil {
		t.Fatalf("remove chapter without lessons: %v", err)
	}

	if err := repo.Update(ctx, stored); err != nil {
		t.Fatalf("update course with lessons present: %v", err)
	}

	reloaded, err := repo.FindByID(ctx, mustCourseID(t, "course-lesson"))
	if err != nil {
		t.Fatalf("find course again: %v", err)
	}
	if reloaded.Version != 2 {
		t.Fatalf("version = %d, want 2", reloaded.Version)
	}

	// Moving ch-3 to the front gives ch-3, ch-1, ch-2. Adding ch-4 appends it.
	// Removing ch-3 then leaves ch-1, ch-2, ch-4, renumbered from 1.
	order := []string{"course-lesson-ch-1", "course-lesson-ch-2", "course-lesson-ch-4"}
	chapters := reloaded.Course.Chapters()
	if len(chapters) != len(order) {
		t.Fatalf("chapters = %d, want %d", len(chapters), len(order))
	}
	for i, id := range order {
		if chapters[i].ID().String() != id {
			t.Fatalf("chapter %d = %q, want %q", i, chapters[i].ID().String(), id)
		}
		if chapters[i].Position().Int() != i+1 {
			t.Fatalf("chapter %d position = %d, want %d", i, chapters[i].Position().Int(), i+1)
		}
	}
	if chapters[0].Title().String() != "Renamed chapter" {
		t.Fatalf("renamed chapter title = %q, want Renamed chapter", chapters[0].Title().String())
	}
	if !chapters[0].CreatedAt().Equal(testBase.Add(time.Minute)) {
		t.Fatalf("renamed chapter created at = %s, want its original create time", chapters[0].CreatedAt())
	}

	var lessonRows int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM lessons WHERE course_id = $1", "course-lesson").Scan(&lessonRows); err != nil {
		t.Fatalf("count lessons: %v", err)
	}
	if lessonRows != 2 {
		t.Fatalf("stored lesson rows = %d, want 2", lessonRows)
	}
}

func TestCourseRepositoryUpdateRejectsRemovedChapterWithLessons(t *testing.T) {
	repo, pool := testDB(t)
	ctx := context.Background()

	if err := repo.Create(ctx, newCourse(t, "course-guard", 2, testBase)); err != nil {
		t.Fatalf("create course: %v", err)
	}
	insertLessonInChapter(t, pool, "lesson-guard", "course-guard", "course-guard-ch-1", testBase.Add(time.Hour))

	stored, err := repo.FindByID(ctx, mustCourseID(t, "course-guard"))
	if err != nil {
		t.Fatalf("find course: %v", err)
	}
	at := testBase.Add(2 * time.Hour)

	// Remove the chapter that has a lesson, and also rename the course, so a
	// failed rollback would be visible in both tables.
	if err := stored.Course.RemoveChapter(mustChapterID(t, "course-guard-ch-1"), at); err != nil {
		t.Fatalf("remove chapter: %v", err)
	}
	renamed, err := domaincourse.NewTitle("Should not persist")
	if err != nil {
		t.Fatalf("build title: %v", err)
	}
	if err := stored.Course.Rename(renamed, at); err != nil {
		t.Fatalf("rename course: %v", err)
	}

	err = repo.Update(ctx, stored)
	if !errors.Is(err, outbound.ErrChapterHasLessons) {
		t.Fatalf("update error = %v, want ErrChapterHasLessons", err)
	}

	after, err := repo.FindByID(ctx, mustCourseID(t, "course-guard"))
	if err != nil {
		t.Fatalf("load after refused update: %v", err)
	}
	if after.Version != 1 {
		t.Fatalf("version = %d, want 1 (the refused write must not bump it)", after.Version)
	}
	if after.Course.Title().String() != "Course course-guard" {
		t.Fatalf("title = %q, want the stored title", after.Course.Title().String())
	}
	if after.Course.ChapterCount() != 2 {
		t.Fatalf("chapters = %d, want 2", after.Course.ChapterCount())
	}
	if after.Course.Chapters()[0].ID().String() != "course-guard-ch-1" {
		t.Fatalf("first chapter = %q, want course-guard-ch-1", after.Course.Chapters()[0].ID().String())
	}

	var lessonRows int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM lessons WHERE course_id = $1", "course-guard").Scan(&lessonRows); err != nil {
		t.Fatalf("count lessons: %v", err)
	}
	if lessonRows != 1 {
		t.Fatalf("stored lesson rows = %d, want 1", lessonRows)
	}
}

func TestCourseRepositoryUpdateRejectsStaleVersion(t *testing.T) {
	repo, pool := testDB(t)
	ctx := context.Background()

	if err := repo.Create(ctx, newCourse(t, "course-c", 2, testBase)); err != nil {
		t.Fatalf("create course: %v", err)
	}

	first, err := repo.FindByID(ctx, mustCourseID(t, "course-c"))
	if err != nil {
		t.Fatalf("first load: %v", err)
	}
	second, err := repo.FindByID(ctx, mustCourseID(t, "course-c"))
	if err != nil {
		t.Fatalf("second load: %v", err)
	}

	firstTitle, err := domaincourse.NewTitle("First writer")
	if err != nil {
		t.Fatalf("build title: %v", err)
	}
	if err := first.Course.Rename(firstTitle, testBase.Add(2*time.Hour)); err != nil {
		t.Fatalf("rename first: %v", err)
	}
	if err := repo.Update(ctx, first); err != nil {
		t.Fatalf("first update: %v", err)
	}

	// The second reader still holds version 1 and also removes a chapter, so a
	// refused write here would be visible in both tables.
	secondTitle, err := domaincourse.NewTitle("Second writer")
	if err != nil {
		t.Fatalf("build title: %v", err)
	}
	if err := second.Course.Rename(secondTitle, testBase.Add(2*time.Hour)); err != nil {
		t.Fatalf("rename second: %v", err)
	}
	if err := second.Course.RemoveChapter(mustChapterID(t, "course-c-ch-1"), testBase.Add(2*time.Hour)); err != nil {
		t.Fatalf("remove chapter on second: %v", err)
	}

	err = repo.Update(ctx, second)
	if !errors.Is(err, outbound.ErrCourseConflict) {
		t.Fatalf("second update error = %v, want ErrCourseConflict", err)
	}

	after, err := repo.FindByID(ctx, mustCourseID(t, "course-c"))
	if err != nil {
		t.Fatalf("load after conflict: %v", err)
	}
	if after.Version != 2 {
		t.Fatalf("version = %d, want 2 (the refused write must not bump it)", after.Version)
	}
	if after.Course.Title().String() != "First writer" {
		t.Fatalf("title = %q, want First writer", after.Course.Title().String())
	}
	if after.Course.ChapterCount() != 2 {
		t.Fatalf("chapters = %d, want 2 (the refused write must not delete rows)", after.Course.ChapterCount())
	}

	var chapterRows int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM course_chapters WHERE course_id = $1", "course-c").Scan(&chapterRows); err != nil {
		t.Fatalf("count chapters: %v", err)
	}
	if chapterRows != 2 {
		t.Fatalf("stored chapter rows = %d, want 2", chapterRows)
	}
}

func TestCourseRepositoryUpdateMissingCourse(t *testing.T) {
	repo, _ := testDB(t)

	err := repo.Update(context.Background(), outbound.StoredCourse{
		Course:  newCourse(t, "ghost", 1, testBase),
		Version: 1,
	})
	if !errors.Is(err, outbound.ErrCourseNotFound) {
		t.Fatalf("error = %v, want ErrCourseNotFound", err)
	}
}

func TestCourseRepositoryCreateRollsBackOnDuplicate(t *testing.T) {
	repo, pool := testDB(t)
	ctx := context.Background()

	if err := repo.Create(ctx, newCourse(t, "course-dupe", 1, testBase)); err != nil {
		t.Fatalf("first create: %v", err)
	}

	// A second aggregate with the same course ID fails on the primary key.
	err := repo.Create(ctx, newCourse(t, "course-dupe", 3, testBase.Add(time.Hour)))
	if err == nil {
		t.Fatal("expected the duplicate create to fail, got nil")
	}
	if got := pgCode(t, err); got != "23505" {
		t.Fatalf("sql state = %q, want 23505", got)
	}

	var chapterRows int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM course_chapters WHERE course_id = $1", "course-dupe").Scan(&chapterRows); err != nil {
		t.Fatalf("count chapters: %v", err)
	}
	if chapterRows != 1 {
		t.Fatalf("stored chapter rows = %d, want the 1 row of the first create", chapterRows)
	}
}

func TestCourseRepositoryListReturnsPagesAndChapters(t *testing.T) {
	repo, _ := testDB(t)
	ctx := context.Background()

	create := func(id string, chapters int, createdAt time.Time) {
		t.Helper()
		if err := repo.Create(ctx, newCourse(t, id, chapters, createdAt)); err != nil {
			t.Fatalf("create %s: %v", id, err)
		}
	}
	create("course-old", 1, testBase)
	create("course-mid", 2, testBase.Add(time.Hour))
	create("course-new", 3, testBase.Add(2*time.Hour))

	first, total, err := repo.List(ctx, outbound.CourseFilter{OwnerID: testOwnerID, Limit: 2, Offset: 0})
	if err != nil {
		t.Fatalf("list page 1: %v", err)
	}
	if total != 3 {
		t.Fatalf("total = %d, want 3", total)
	}
	if len(first) != 2 {
		t.Fatalf("page 1 items = %d, want 2", len(first))
	}
	if first[0].Course.ID().String() != "course-new" || first[1].Course.ID().String() != "course-mid" {
		t.Fatalf("page 1 order = %q, %q; want course-new, course-mid", first[0].Course.ID().String(), first[1].Course.ID().String())
	}
	if first[0].Version != 1 || first[1].Version != 1 {
		t.Fatalf("page 1 versions = %d, %d; want 1, 1", first[0].Version, first[1].Version)
	}
	if first[0].Course.ChapterCount() != 3 || first[1].Course.ChapterCount() != 2 {
		t.Fatalf("chapter counts = %d, %d; want 3, 2", first[0].Course.ChapterCount(), first[1].Course.ChapterCount())
	}
	if first[0].Course.Chapters()[0].ID().String() != "course-new-ch-1" {
		t.Fatalf("first chapter of course-new = %q, want course-new-ch-1", first[0].Course.Chapters()[0].ID().String())
	}

	second, total, err := repo.List(ctx, outbound.CourseFilter{OwnerID: testOwnerID, Limit: 2, Offset: 2})
	if err != nil {
		t.Fatalf("list page 2: %v", err)
	}
	if total != 3 {
		t.Fatalf("page 2 total = %d, want 3", total)
	}
	if len(second) != 1 || second[0].Course.ID().String() != "course-old" {
		t.Fatalf("page 2 items = %d, first = %q; want 1 item course-old", len(second), second[0].Course.ID().String())
	}

	empty, total, err := repo.List(ctx, outbound.CourseFilter{OwnerID: testOwnerID, Limit: 2, Offset: 10})
	if err != nil {
		t.Fatalf("list beyond the end: %v", err)
	}
	if total != 3 || len(empty) != 0 {
		t.Fatalf("beyond the end: total = %d items = %d, want 3 and 0", total, len(empty))
	}
}

func TestCourseRepositoryRestoresPublishedCourse(t *testing.T) {
	repo, _ := testDB(t)
	ctx := context.Background()

	c := newCourse(t, "course-pub", 2, testBase)
	publishAll(t, c)
	if err := repo.Create(ctx, c); err != nil {
		t.Fatalf("create published course: %v", err)
	}

	stored, err := repo.FindByID(ctx, c.ID())
	if err != nil {
		t.Fatalf("find published course: %v", err)
	}
	if stored.Course.Status() != domaincourse.StatusPublished {
		t.Fatalf("status = %q, want published", stored.Course.Status())
	}
	for i, ch := range stored.Course.Chapters() {
		if ch.Status() != chapter.StatusPublished {
			t.Fatalf("chapter %d status = %q, want published", i, ch.Status())
		}
	}
	if stored.Version != 1 {
		t.Fatalf("version = %d, want 1", stored.Version)
	}
}

func TestCourseRepositoryRejectsBrokenStoredOrder(t *testing.T) {
	repo, pool := testDB(t)
	ctx := context.Background()

	if err := repo.Create(ctx, newCourse(t, "course-broken", 2, testBase)); err != nil {
		t.Fatalf("create course: %v", err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM course_chapters WHERE course_id = $1 AND position = 1", "course-broken"); err != nil {
		t.Fatalf("break the order: %v", err)
	}

	_, err := repo.FindByID(ctx, mustCourseID(t, "course-broken"))
	if err == nil {
		t.Fatal("expected a stored-order error, got nil")
	}
	if got := customerrors.CodeOf(err); got != "chapter_order_invalid" {
		t.Fatalf("code = %q, want chapter_order_invalid (error: %v)", got, err)
	}
}

func TestSchemaRejectsDuplicateChapterPosition(t *testing.T) {
	repo, pool := testDB(t)
	ctx := context.Background()

	if err := repo.Create(ctx, newCourse(t, "course-pos", 1, testBase)); err != nil {
		t.Fatalf("create course: %v", err)
	}

	_, err := pool.Exec(ctx, `
		INSERT INTO course_chapters (course_id, id, title, position, status, created_at, updated_at)
		VALUES ($1, $2, $3, 1, 'draft', $4, $4)`,
		"course-pos", "other-chapter", "Other chapter", testBase,
	)
	if err == nil {
		t.Fatal("expected a duplicate position error, got nil")
	}
	if got := pgCode(t, err); got != "23505" {
		t.Fatalf("sql state = %q, want 23505", got)
	}
}

func TestSchemaRejectsLongCourseID(t *testing.T) {
	_, pool := testDB(t)

	long := strings.Repeat("a", 101)
	_, err := pool.Exec(context.Background(), `
		INSERT INTO courses (id, title, summary, status, version, created_at, updated_at)
		VALUES ($1, 'Title', '', 'draft', 1, $2, $2)`, long, testBase)
	if err == nil {
		t.Fatal("expected a check violation for a 101 character course id, got nil")
	}
	if got := pgCode(t, err); got != "23514" {
		t.Fatalf("sql state = %q, want 23514", got)
	}
}

func TestSchemaRejectsLongChapterID(t *testing.T) {
	repo, pool := testDB(t)
	ctx := context.Background()

	if err := repo.Create(ctx, newCourse(t, "course-long", 1, testBase)); err != nil {
		t.Fatalf("create course: %v", err)
	}

	long := strings.Repeat("b", 101)
	_, err := pool.Exec(ctx, `
		INSERT INTO course_chapters (course_id, id, title, position, status, created_at, updated_at)
		VALUES ($1, $2, 'Title', 2, 'draft', $3, $3)`,
		"course-long", long, testBase,
	)
	if err == nil {
		t.Fatal("expected a check violation for a 101 character chapter id, got nil")
	}
	if got := pgCode(t, err); got != "23514" {
		t.Fatalf("sql state = %q, want 23514", got)
	}
}

func TestCourseRepositoryListScopesByOwner(t *testing.T) {
	repo, pool := testDB(t)
	ctx := context.Background()

	if err := seedTestUser(ctx, pool, "other-author", "student", "author"); err != nil {
		t.Fatalf("seed other author: %v", err)
	}
	if err := repo.Create(ctx, newCourseOwnedBy(t, "course-mine", testOwnerID, 1, testBase)); err != nil {
		t.Fatalf("create own course: %v", err)
	}
	if err := repo.Create(ctx, newCourseOwnedBy(t, "course-theirs", "other-author", 1, testBase.Add(time.Hour))); err != nil {
		t.Fatalf("create other course: %v", err)
	}

	mine, total, err := repo.List(ctx, outbound.CourseFilter{OwnerID: testOwnerID, Limit: 10})
	if err != nil {
		t.Fatalf("list own courses: %v", err)
	}
	if total != 1 || len(mine) != 1 || mine[0].Course.ID().String() != "course-mine" {
		t.Fatalf("own list = total %d, %d items; want only course-mine", total, len(mine))
	}

	theirs, total, err := repo.List(ctx, outbound.CourseFilter{OwnerID: "other-author", Limit: 10})
	if err != nil {
		t.Fatalf("list other courses: %v", err)
	}
	if total != 1 || len(theirs) != 1 || theirs[0].Course.ID().String() != "course-theirs" {
		t.Fatalf("other list = total %d, %d items; want only course-theirs", total, len(theirs))
	}

	if _, _, err := repo.List(ctx, outbound.CourseFilter{Limit: 10}); err == nil {
		t.Fatal("list without an owner scope must fail")
	}

	stored, err := repo.FindByID(ctx, mustCourseID(t, "course-theirs"))
	if err != nil {
		t.Fatalf("find other course: %v", err)
	}
	if stored.Course.OwnerID() != "other-author" {
		t.Fatalf("owner = %q, want other-author", stored.Course.OwnerID())
	}
}

func TestCourseRepositoryRejectsUnknownOwner(t *testing.T) {
	repo, _ := testDB(t)

	err := repo.Create(context.Background(), newCourseOwnedBy(t, "course-ghost", "ghost-user", 1, testBase))
	if err == nil {
		t.Fatal("expected the owner foreign key to reject an unknown user")
	}
	if got := pgCode(t, err); got != "23503" {
		t.Fatalf("sql state = %q, want 23503", got)
	}
}
