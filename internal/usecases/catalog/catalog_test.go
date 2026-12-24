package catalog_test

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
	cataloguc "github.com/seplatform/backend/internal/usecases/catalog"
)

var testBase = time.Date(2026, time.December, 12, 10, 0, 0, 0, time.UTC)

// fakePublishedReader is an in-memory PublishedCourseReader. By default it
// returns only published courses, like the PostgreSQL adapter. The
// returnDrafts switches let a test simulate a reader that breaks its contract.
type fakePublishedReader struct {
	courses      map[string]outbound.StoredCourse
	listErr      error
	findErr      error
	lastFilter   outbound.CourseFilter
	returnDrafts bool
	listCalls    int
	findCalls    int
}

func newFakePublishedReader() *fakePublishedReader {
	return &fakePublishedReader{courses: make(map[string]outbound.StoredCourse)}
}

func (r *fakePublishedReader) ListPublished(_ context.Context, filter outbound.CourseFilter) ([]outbound.StoredCourse, int, error) {
	r.lastFilter = filter
	r.listCalls++
	if r.listErr != nil {
		return nil, 0, r.listErr
	}
	items := make([]outbound.StoredCourse, 0, len(r.courses))
	for _, stored := range r.courses {
		if stored.Course == nil {
			continue
		}
		if stored.Course.IsPublished() || r.returnDrafts {
			items = append(items, stored)
		}
	}
	return items, len(items), nil
}

func (r *fakePublishedReader) FindPublishedByID(_ context.Context, id domaincourse.ID) (outbound.StoredCourse, error) {
	r.findCalls++
	if r.findErr != nil {
		return outbound.StoredCourse{}, r.findErr
	}
	stored, ok := r.courses[id.String()]
	if !ok {
		return outbound.StoredCourse{}, outbound.ErrCourseNotFound
	}
	if !stored.Course.IsPublished() && !r.returnDrafts {
		return outbound.StoredCourse{}, outbound.ErrCourseNotFound
	}
	return stored, nil
}

// newTestCourse builds a course with the given chapters. A published course
// has every chapter published, as the domain requires.
func newTestCourse(t *testing.T, rawID string, chapters int, published bool, createdAt time.Time) *domaincourse.Course {
	t.Helper()

	title, err := domaincourse.NewTitle("Course " + rawID)
	if err != nil {
		t.Fatalf("build title: %v", err)
	}
	summary, err := domaincourse.NewSummary("Summary of " + rawID)
	if err != nil {
		t.Fatalf("build summary: %v", err)
	}
	id, err := domaincourse.NewID(rawID)
	if err != nil {
		t.Fatalf("build course id: %v", err)
	}
	c, err := domaincourse.New(id, "user-1", title, summary, createdAt)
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

	if published {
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
	if got := customerrors.CodeOf(err); got != code {
		t.Fatalf("code = %q, want %q (error: %v)", got, code, err)
	}
}

func TestListPublicCoursesReturnsPublishedOnly(t *testing.T) {
	reader := newFakePublishedReader()
	reader.returnDrafts = true
	reader.courses["course-pub"] = outbound.StoredCourse{Course: newTestCourse(t, "course-pub", 2, true, testBase), Version: 4}
	reader.courses["course-draft"] = outbound.StoredCourse{Course: newTestCourse(t, "course-draft", 1, false, testBase), Version: 1}

	uc := cataloguc.NewListPublicCourses(reader)
	list, err := uc.List(context.Background(), inbound.ListPublicCoursesInput{})
	if err != nil {
		t.Fatalf("list public courses: %v", err)
	}

	if len(list.Items) != 1 {
		t.Fatalf("items = %d, want 1 (draft must not reach a public view)", len(list.Items))
	}
	item := list.Items[0]
	if item.ID != "course-pub" {
		t.Fatalf("item id = %q, want course-pub", item.ID)
	}
	if item.ChapterCount != 2 {
		t.Fatalf("chapter count = %d, want 2", item.ChapterCount)
	}
	if item.Title != "Course course-pub" || item.Summary != "Summary of course-pub" {
		t.Fatalf("item = %+v, want title and summary of course-pub", item)
	}
}

func TestListPublicCoursesPaging(t *testing.T) {
	reader := newFakePublishedReader()
	uc := cataloguc.NewListPublicCourses(reader)

	cases := []struct {
		name       string
		in         inbound.ListPublicCoursesInput
		wantPage   int
		wantSize   int
		wantLimit  int
		wantOffset int
	}{
		{name: "defaults", in: inbound.ListPublicCoursesInput{}, wantPage: 1, wantSize: 20, wantLimit: 20, wantOffset: 0},
		{name: "negative page", in: inbound.ListPublicCoursesInput{Page: -3, PageSize: 0}, wantPage: 1, wantSize: 20, wantLimit: 20, wantOffset: 0},
		{name: "capped size", in: inbound.ListPublicCoursesInput{Page: 1, PageSize: 500}, wantPage: 1, wantSize: 100, wantLimit: 100, wantOffset: 0},
		{name: "explicit page", in: inbound.ListPublicCoursesInput{Page: 3, PageSize: 2}, wantPage: 3, wantSize: 2, wantLimit: 2, wantOffset: 4},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			list, err := uc.List(context.Background(), tc.in)
			if err != nil {
				t.Fatalf("list public courses: %v", err)
			}
			if list.Page != tc.wantPage || list.PageSize != tc.wantSize {
				t.Fatalf("page/size = %d/%d, want %d/%d", list.Page, list.PageSize, tc.wantPage, tc.wantSize)
			}
			if reader.lastFilter.Limit != tc.wantLimit || reader.lastFilter.Offset != tc.wantOffset {
				t.Fatalf("filter = %+v, want limit %d offset %d", reader.lastFilter, tc.wantLimit, tc.wantOffset)
			}
		})
	}
}

func TestListPublicCoursesReaderErrorIsInternal(t *testing.T) {
	reader := newFakePublishedReader()
	reader.listErr = errors.New("database is down")

	_, err := cataloguc.NewListPublicCourses(reader).List(context.Background(), inbound.ListPublicCoursesInput{})
	wantKind(t, err, customerrors.KindInternal)
	wantCode(t, err, "course_list_failed")
}

func TestGetPublicCourseReturnsPublishedDetail(t *testing.T) {
	reader := newFakePublishedReader()
	reader.courses["course-pub"] = outbound.StoredCourse{Course: newTestCourse(t, "course-pub", 2, true, testBase), Version: 4}

	view, err := cataloguc.NewGetPublicCourse(reader).Get(context.Background(), inbound.GetPublicCourseInput{CourseID: "course-pub"})
	if err != nil {
		t.Fatalf("get public course: %v", err)
	}
	if view.ID != "course-pub" || view.Title != "Course course-pub" || view.Summary != "Summary of course-pub" {
		t.Fatalf("view = %+v, want course-pub data", view)
	}
	if len(view.Chapters) != 2 {
		t.Fatalf("chapters = %d, want 2", len(view.Chapters))
	}
	for i, ch := range view.Chapters {
		if ch.Position != i+1 {
			t.Fatalf("chapter %d position = %d, want %d", i, ch.Position, i+1)
		}
	}
	if view.Chapters[0].ID != "course-pub-ch-1" || view.Chapters[0].Title != "Chapter 1" {
		t.Fatalf("first chapter = %+v, want course-pub-ch-1 / Chapter 1", view.Chapters[0])
	}
}

func TestGetPublicCourseHidesDraftAndMissing(t *testing.T) {
	reader := newFakePublishedReader()
	reader.courses["course-draft"] = outbound.StoredCourse{Course: newTestCourse(t, "course-draft", 1, false, testBase), Version: 1}
	uc := cataloguc.NewGetPublicCourse(reader)

	t.Run("draft from reader", func(t *testing.T) {
		_, err := uc.Get(context.Background(), inbound.GetPublicCourseInput{CourseID: "course-draft"})
		wantKind(t, err, customerrors.KindNotFound)
		wantCode(t, err, "course_not_found")
	})

	t.Run("draft even when reader breaks contract", func(t *testing.T) {
		reader.returnDrafts = true
		_, err := uc.Get(context.Background(), inbound.GetPublicCourseInput{CourseID: "course-draft"})
		wantKind(t, err, customerrors.KindNotFound)
		wantCode(t, err, "course_not_found")
		reader.returnDrafts = false
	})

	t.Run("missing", func(t *testing.T) {
		_, err := uc.Get(context.Background(), inbound.GetPublicCourseInput{CourseID: "missing"})
		wantKind(t, err, customerrors.KindNotFound)
		wantCode(t, err, "course_not_found")
	})
}

func TestGetPublicCourseRejectsInvalidID(t *testing.T) {
	reader := newFakePublishedReader()
	uc := cataloguc.NewGetPublicCourse(reader)

	_, err := uc.Get(context.Background(), inbound.GetPublicCourseInput{CourseID: "   "})
	wantKind(t, err, customerrors.KindInvalid)
	if reader.findCalls != 0 {
		t.Fatalf("reader was called %d times, want 0", reader.findCalls)
	}
}

func TestGetPublicCourseReaderErrorIsInternal(t *testing.T) {
	reader := newFakePublishedReader()
	reader.findErr = errors.New("database is down")

	_, err := cataloguc.NewGetPublicCourse(reader).Get(context.Background(), inbound.GetPublicCourseInput{CourseID: "course-1"})
	wantKind(t, err, customerrors.KindInternal)
	wantCode(t, err, "course_load_failed")
}
