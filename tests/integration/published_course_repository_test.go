package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/seplatform/backend/internal/adapters/outbound/postgres"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// createPublishedCourse stores a new course and publishes all of its
// chapters and the course itself, so it is visible to public readers.
func createPublishedCourse(t *testing.T, repo *postgres.CourseRepository, rawID string, chapters int, createdAt time.Time) {
	t.Helper()
	ctx := context.Background()

	c := newCourse(t, rawID, chapters, createdAt)
	if err := repo.Create(ctx, c); err != nil {
		t.Fatalf("create course %q: %v", rawID, err)
	}

	stored, err := repo.FindByID(ctx, c.ID())
	if err != nil {
		t.Fatalf("load course %q: %v", rawID, err)
	}
	publishAll(t, stored.Course)
	if err := repo.Update(ctx, stored); err != nil {
		t.Fatalf("publish course %q: %v", rawID, err)
	}
}

func TestPublishedCourseRepositoryListsOnlyPublishedCourses(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	repo := postgres.NewCourseRepository(pool)
	reader := postgres.NewPublishedCourseRepository(pool)

	createPublishedCourse(t, repo, "course-public", 2, testBase)

	draft := newCourse(t, "course-draft", 1, testBase.Add(time.Hour))
	if err := repo.Create(ctx, draft); err != nil {
		t.Fatalf("create draft course: %v", err)
	}

	items, total, err := reader.ListPublished(ctx, outbound.CourseFilter{Limit: 10})
	if err != nil {
		t.Fatalf("list published courses: %v", err)
	}
	if total != 1 {
		t.Fatalf("total = %d, want 1 (the draft course must not be counted)", total)
	}
	if len(items) != 1 {
		t.Fatalf("items = %d, want 1 (the draft course must not be listed)", len(items))
	}

	item := items[0]
	if item.Course == nil {
		t.Fatal("listed course is nil")
	}
	if item.Course.ID().String() != "course-public" {
		t.Fatalf("listed course = %q, want course-public", item.Course.ID().String())
	}
	if !item.Course.IsPublished() {
		t.Fatalf("listed course status = %q, want published", item.Course.Status())
	}
	if item.Version != 2 {
		t.Fatalf("listed version = %d, want 2", item.Version)
	}
	if item.Course.ChapterCount() != 2 {
		t.Fatalf("chapter count = %d, want 2", item.Course.ChapterCount())
	}

	got, err := reader.FindPublishedByID(ctx, mustCourseID(t, "course-public"))
	if err != nil {
		t.Fatalf("find published course: %v", err)
	}
	if got.Version != 2 || got.Course == nil || got.Course.ChapterCount() != 2 {
		t.Fatalf("found course = %+v, want version 2 with 2 chapters", got)
	}

	if _, err := reader.FindPublishedByID(ctx, mustCourseID(t, "course-draft")); !errors.Is(err, outbound.ErrCourseNotFound) {
		t.Fatalf("draft lookup error = %v, want ErrCourseNotFound", err)
	}
	if _, err := reader.FindPublishedByID(ctx, mustCourseID(t, "missing-course")); !errors.Is(err, outbound.ErrCourseNotFound) {
		t.Fatalf("missing lookup error = %v, want ErrCourseNotFound", err)
	}
}
