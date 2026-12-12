package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/seplatform/backend/internal/adapters/outbound/postgres"
	"github.com/seplatform/backend/internal/domain/chapter"
	domaincourse "github.com/seplatform/backend/internal/domain/course"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
	"github.com/seplatform/backend/migrations"
)

// These tests need a real PostgreSQL server. Set TEST_DATABASE_URL to a
// database that may be emptied, for example:
//
//	TEST_DATABASE_URL='postgres://postgres:postgres@localhost:5432/seplatform_test?sslmode=disable' go test ./internal/adapters/outbound/postgres
//
// Without the variable every test in this file is skipped, so a machine
// without a database still gets a green run.

var testBase = time.Date(2026, time.December, 12, 10, 0, 0, 0, time.UTC)

var (
	migrateOnce sync.Once
	migrateErr  error
)

func testDB(t *testing.T) (*postgres.CourseRepository, *pgxpool.Pool) {
	t.Helper()

	url := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to run the PostgreSQL integration tests")
	}

	migrateOnce.Do(func() {
		migrateErr = applyMigrations(url)
	})
	if migrateErr != nil {
		t.Fatalf("apply migrations: %v", migrateErr)
	}

	ctx := context.Background()
	pool, err := postgres.OpenPool(ctx, url, 4, 0, 5*time.Second)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)

	if _, err := pool.Exec(ctx, "TRUNCATE course_chapters, courses CASCADE"); err != nil {
		t.Fatalf("truncate tables: %v", err)
	}

	return postgres.NewCourseRepository(pool), pool
}

func applyMigrations(url string) error {
	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("read embedded migrations: %w", err)
	}

	m, err := migrate.NewWithSourceInstance("iofs", source, migrateURL(url))
	if err != nil {
		return fmt.Errorf("open migrations: %w", err)
	}
	defer func() {
		_, _ = m.Close()
	}()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	return nil
}

// migrateURL points the migration driver at the pgx5 URL scheme.
func migrateURL(url string) string {
	switch {
	case strings.HasPrefix(url, "postgres://"):
		return "pgx5://" + strings.TrimPrefix(url, "postgres://")
	case strings.HasPrefix(url, "postgresql://"):
		return "pgx5://" + strings.TrimPrefix(url, "postgresql://")
	default:
		return url
	}
}

func mustCourseID(t *testing.T, raw string) domaincourse.ID {
	t.Helper()
	id, err := domaincourse.NewID(raw)
	if err != nil {
		t.Fatalf("build course id %q: %v", raw, err)
	}
	return id
}

// newCourse builds a draft course with the given number of draft chapters.
func newCourse(t *testing.T, rawID string, chapters int, createdAt time.Time) *domaincourse.Course {
	t.Helper()

	title, err := domaincourse.NewTitle("Course " + rawID)
	if err != nil {
		t.Fatalf("build title: %v", err)
	}
	summary, err := domaincourse.NewSummary("Summary of " + rawID)
	if err != nil {
		t.Fatalf("build summary: %v", err)
	}

	c, err := domaincourse.New(mustCourseID(t, rawID), title, summary, createdAt)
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

	first, total, err := repo.List(ctx, outbound.CourseFilter{Limit: 2, Offset: 0})
	if err != nil {
		t.Fatalf("list page 1: %v", err)
	}
	if total != 3 {
		t.Fatalf("total = %d, want 3", total)
	}
	if len(first) != 2 {
		t.Fatalf("page 1 items = %d, want 2", len(first))
	}
	if first[0].ID().String() != "course-new" || first[1].ID().String() != "course-mid" {
		t.Fatalf("page 1 order = %q, %q; want course-new, course-mid", first[0].ID().String(), first[1].ID().String())
	}
	if first[0].ChapterCount() != 3 || first[1].ChapterCount() != 2 {
		t.Fatalf("chapter counts = %d, %d; want 3, 2", first[0].ChapterCount(), first[1].ChapterCount())
	}
	if first[0].Chapters()[0].ID().String() != "course-new-ch-1" {
		t.Fatalf("first chapter of course-new = %q, want course-new-ch-1", first[0].Chapters()[0].ID().String())
	}

	second, total, err := repo.List(ctx, outbound.CourseFilter{Limit: 2, Offset: 2})
	if err != nil {
		t.Fatalf("list page 2: %v", err)
	}
	if total != 3 {
		t.Fatalf("page 2 total = %d, want 3", total)
	}
	if len(second) != 1 || second[0].ID().String() != "course-old" {
		t.Fatalf("page 2 items = %d, first = %q; want 1 item course-old", len(second), second[0].ID().String())
	}

	empty, total, err := repo.List(ctx, outbound.CourseFilter{Limit: 2, Offset: 10})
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
