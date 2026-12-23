package course_test

import (
	"testing"
	"time"

	"github.com/seplatform/backend/internal/domain/chapter"
	"github.com/seplatform/backend/internal/domain/course"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

var base = time.Date(2026, time.December, 12, 10, 0, 0, 0, time.UTC)

func mustCourseID(t *testing.T, raw string) course.ID {
	t.Helper()
	id, err := course.NewID(raw)
	if err != nil {
		t.Fatalf("build course id: %v", err)
	}
	return id
}

func mustCourseTitle(t *testing.T, raw string) course.Title {
	t.Helper()
	title, err := course.NewTitle(raw)
	if err != nil {
		t.Fatalf("build course title: %v", err)
	}
	return title
}

func mustSummary(t *testing.T, raw string) course.Summary {
	t.Helper()
	summary, err := course.NewSummary(raw)
	if err != nil {
		t.Fatalf("build summary: %v", err)
	}
	return summary
}

func mustChapterID(t *testing.T, raw string) chapter.ID {
	t.Helper()
	id, err := chapter.NewID(raw)
	if err != nil {
		t.Fatalf("build chapter id: %v", err)
	}
	return id
}

func mustChapterTitle(t *testing.T, raw string) chapter.Title {
	t.Helper()
	title, err := chapter.NewTitle(raw)
	if err != nil {
		t.Fatalf("build chapter title: %v", err)
	}
	return title
}

func mustPosition(t *testing.T, n int) chapter.Position {
	t.Helper()
	position, err := chapter.NewPosition(n)
	if err != nil {
		t.Fatalf("build position: %v", err)
	}
	return position
}

func newCourse(t *testing.T) *course.Course {
	t.Helper()
	c, err := course.New(mustCourseID(t, "course-1"), "user-1", mustCourseTitle(t, "  Go Basics  "), mustSummary(t, "First course"), base)
	if err != nil {
		t.Fatalf("new course: %v", err)
	}
	return c
}

func addChapter(t *testing.T, c *course.Course, id string, title string, at time.Time) chapter.Chapter {
	t.Helper()
	added, err := c.AddChapter(mustChapterID(t, id), mustChapterTitle(t, title), at)
	if err != nil {
		t.Fatalf("add chapter %s: %v", id, err)
	}
	return added
}

func TestRenameChapter(t *testing.T) {
	c := newCourse(t)
	addChapter(t, c, "ch-1", "Old title", base.Add(1*time.Minute))

	if err := c.RenameChapter(mustChapterID(t, "ch-1"), mustChapterTitle(t, "  New title  "), base.Add(2*time.Minute)); err != nil {
		t.Fatalf("rename chapter: %v", err)
	}

	ch, err := c.Chapter(mustChapterID(t, "ch-1"))
	if err != nil {
		t.Fatalf("read chapter: %v", err)
	}
	if got := ch.Title().String(); got != "New title" {
		t.Fatalf("chapter title = %q, want New title", got)
	}
	if !ch.UpdatedAt().Equal(base.Add(2 * time.Minute)) {
		t.Fatalf("chapter change time = %v, want %v", ch.UpdatedAt(), base.Add(2*time.Minute))
	}
	if !c.UpdatedAt().Equal(base.Add(2 * time.Minute)) {
		t.Fatalf("course change time = %v, want %v", c.UpdatedAt(), base.Add(2*time.Minute))
	}
}

func TestRenameChapterRejectsUnknownChapter(t *testing.T) {
	c := newCourse(t)

	err := c.RenameChapter(mustChapterID(t, "ch-x"), mustChapterTitle(t, "New"), base.Add(time.Minute))
	wantCode(t, err, "chapter_not_found")
	wantKind(t, err, customerrors.KindNotFound)
}

func TestRenameChapterWorksWhenPublished(t *testing.T) {
	c := publishedCourse(t)

	if err := c.RenameChapter(mustChapterID(t, "ch-1"), mustChapterTitle(t, "Renamed"), base.Add(6*time.Minute)); err != nil {
		t.Fatalf("rename chapter of a published course: %v", err)
	}
}

// publishedCourse builds a published course with two published chapters.
func publishedCourse(t *testing.T) *course.Course {
	t.Helper()

	c := newCourse(t)
	addChapter(t, c, "ch-1", "First", base.Add(1*time.Minute))
	addChapter(t, c, "ch-2", "Second", base.Add(2*time.Minute))

	if err := c.PublishChapter(mustChapterID(t, "ch-1"), base.Add(3*time.Minute)); err != nil {
		t.Fatalf("publish ch-1: %v", err)
	}
	if err := c.PublishChapter(mustChapterID(t, "ch-2"), base.Add(4*time.Minute)); err != nil {
		t.Fatalf("publish ch-2: %v", err)
	}
	if err := c.Publish(base.Add(5 * time.Minute)); err != nil {
		t.Fatalf("publish course: %v", err)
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
	if err == nil {
		t.Fatalf("expected error with code %s, got nil", code)
	}
	if got := customerrors.CodeOf(err); got != code {
		t.Fatalf("code = %s, want %s (error: %v)", got, code, err)
	}
}

func positions(t *testing.T, c *course.Course) []int {
	t.Helper()
	out := make([]int, 0, c.ChapterCount())
	for _, ch := range c.Chapters() {
		out = append(out, ch.Position().Int())
	}
	return out
}

func ids(t *testing.T, c *course.Course) []string {
	t.Helper()
	out := make([]string, 0, c.ChapterCount())
	for _, ch := range c.Chapters() {
		out = append(out, ch.ID().String())
	}
	return out
}

func equalStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestNewCourse(t *testing.T) {
	c := newCourse(t)

	if c.Title().String() != "Go Basics" {
		t.Errorf("title = %q, want trimmed %q", c.Title().String(), "Go Basics")
	}
	if c.Status() != course.StatusDraft {
		t.Errorf("status = %q, want %q", c.Status(), course.StatusDraft)
	}
	if c.ChapterCount() != 0 {
		t.Errorf("chapter count = %d, want 0", c.ChapterCount())
	}
	if !c.CreatedAt().Equal(base) || !c.UpdatedAt().Equal(base) {
		t.Errorf("times = %v/%v, want %v", c.CreatedAt(), c.UpdatedAt(), base)
	}
	if c.OwnerID() != "user-1" {
		t.Errorf("owner = %q, want user-1", c.OwnerID())
	}
	if !c.IsOwnedBy("user-1") || c.IsOwnedBy("user-2") || c.IsOwnedBy("") {
		t.Errorf("ownership checks failed for owner %q", c.OwnerID())
	}
}

func TestNewCourseRejectsInvalidInput(t *testing.T) {
	_, err := course.New(course.ID{}, "user-1", mustCourseTitle(t, "Go"), mustSummary(t, ""), base)
	wantKind(t, err, customerrors.KindInvalid)
	wantCode(t, err, "course_id_invalid")

	_, err = course.New(mustCourseID(t, "course-1"), "  ", mustCourseTitle(t, "Go"), mustSummary(t, ""), base)
	wantKind(t, err, customerrors.KindInvalid)
	wantCode(t, err, "course_owner_invalid")

	_, err = course.New(mustCourseID(t, "course-1"), "user-1", course.Title{}, mustSummary(t, ""), base)
	wantKind(t, err, customerrors.KindInvalid)
	wantCode(t, err, "course_title_invalid")

	_, err = course.New(mustCourseID(t, "course-1"), "user-1", mustCourseTitle(t, "Go"), mustSummary(t, ""), time.Time{})
	wantKind(t, err, customerrors.KindInvalid)
	wantCode(t, err, "course_timestamp_invalid")

	_, err = course.NewSummary(string(make([]rune, 2001)))
	wantKind(t, err, customerrors.KindInvalid)
	wantCode(t, err, "course_summary_too_long")
}

func TestAddChapterKeepsOrder(t *testing.T) {
	c := newCourse(t)

	addChapter(t, c, "ch-1", "First", base.Add(1*time.Minute))
	addChapter(t, c, "ch-2", "Second", base.Add(2*time.Minute))
	addChapter(t, c, "ch-3", "Third", base.Add(3*time.Minute))

	if got := positions(t, c); len(got) != 3 || got[0] != 1 || got[1] != 2 || got[2] != 3 {
		t.Fatalf("positions = %v, want [1 2 3]", got)
	}
	if c.ChapterCount() != 3 {
		t.Errorf("chapter count = %d, want 3", c.ChapterCount())
	}

	got, err := c.Chapter(mustChapterID(t, "ch-2"))
	if err != nil {
		t.Fatalf("get chapter: %v", err)
	}
	if got.Title().String() != "Second" {
		t.Errorf("title = %q, want %q", got.Title().String(), "Second")
	}

	_, err = c.AddChapter(mustChapterID(t, "ch-2"), mustChapterTitle(t, "Copy"), base.Add(4*time.Minute))
	wantKind(t, err, customerrors.KindConflict)
	wantCode(t, err, "chapter_already_exists")
}

func TestAddChapterRequiresDraftCourse(t *testing.T) {
	c := publishedCourse(t)

	_, err := c.AddChapter(mustChapterID(t, "ch-3"), mustChapterTitle(t, "Third"), base.Add(6*time.Minute))
	wantKind(t, err, customerrors.KindConflict)
	wantCode(t, err, "course_not_draft")

	err = c.RemoveChapter(mustChapterID(t, "ch-2"), base.Add(6*time.Minute))
	wantKind(t, err, customerrors.KindConflict)
	wantCode(t, err, "course_not_draft")

	err = c.MoveChapter(mustChapterID(t, "ch-2"), mustPosition(t, 1), base.Add(6*time.Minute))
	wantKind(t, err, customerrors.KindConflict)
	wantCode(t, err, "course_not_draft")
}

func TestMoveChapter(t *testing.T) {
	c := newCourse(t)
	addChapter(t, c, "ch-1", "First", base.Add(1*time.Minute))
	addChapter(t, c, "ch-2", "Second", base.Add(2*time.Minute))
	addChapter(t, c, "ch-3", "Third", base.Add(3*time.Minute))

	if err := c.MoveChapter(mustChapterID(t, "ch-1"), mustPosition(t, 3), base.Add(4*time.Minute)); err != nil {
		t.Fatalf("move forward: %v", err)
	}
	if got, want := ids(t, c), []string{"ch-2", "ch-3", "ch-1"}; !equalStrings(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
	if got := positions(t, c); got[0] != 1 || got[1] != 2 || got[2] != 3 {
		t.Fatalf("positions = %v, want [1 2 3]", got)
	}

	if err := c.MoveChapter(mustChapterID(t, "ch-1"), mustPosition(t, 1), base.Add(5*time.Minute)); err != nil {
		t.Fatalf("move backward: %v", err)
	}
	if got, want := ids(t, c), []string{"ch-1", "ch-2", "ch-3"}; !equalStrings(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}

	err := c.MoveChapter(mustChapterID(t, "ch-1"), mustPosition(t, 4), base.Add(6*time.Minute))
	wantKind(t, err, customerrors.KindInvalid)
	wantCode(t, err, "chapter_position_invalid")

	err = c.MoveChapter(mustChapterID(t, "ch-9"), mustPosition(t, 1), base.Add(7*time.Minute))
	wantKind(t, err, customerrors.KindNotFound)
	wantCode(t, err, "chapter_not_found")
}

func TestRemoveChapterClosesGap(t *testing.T) {
	c := newCourse(t)
	addChapter(t, c, "ch-1", "First", base.Add(1*time.Minute))
	addChapter(t, c, "ch-2", "Second", base.Add(2*time.Minute))
	addChapter(t, c, "ch-3", "Third", base.Add(3*time.Minute))

	if err := c.RemoveChapter(mustChapterID(t, "ch-2"), base.Add(4*time.Minute)); err != nil {
		t.Fatalf("remove: %v", err)
	}

	if got, want := ids(t, c), []string{"ch-1", "ch-3"}; !equalStrings(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
	if got := positions(t, c); got[0] != 1 || got[1] != 2 {
		t.Fatalf("positions = %v, want [1 2]", got)
	}

	err := c.RemoveChapter(mustChapterID(t, "ch-2"), base.Add(5*time.Minute))
	wantKind(t, err, customerrors.KindNotFound)
	wantCode(t, err, "chapter_not_found")
}

func TestPublishCourseRequiresPublishedChapters(t *testing.T) {
	c := newCourse(t)

	err := c.Publish(base.Add(time.Minute))
	wantKind(t, err, customerrors.KindConflict)
	wantCode(t, err, "course_empty")

	addChapter(t, c, "ch-1", "First", base.Add(2*time.Minute))
	err = c.Publish(base.Add(3 * time.Minute))
	wantKind(t, err, customerrors.KindConflict)
	wantCode(t, err, "chapter_not_published")

	if err := c.PublishChapter(mustChapterID(t, "ch-1"), base.Add(4*time.Minute)); err != nil {
		t.Fatalf("publish chapter: %v", err)
	}
	if err := c.Publish(base.Add(5 * time.Minute)); err != nil {
		t.Fatalf("publish course: %v", err)
	}
	if !c.IsPublished() {
		t.Fatal("course must be published")
	}

	err = c.Publish(base.Add(6 * time.Minute))
	wantKind(t, err, customerrors.KindConflict)
	wantCode(t, err, "course_already_published")
}

func TestUnpublishCourse(t *testing.T) {
	c := publishedCourse(t)

	if err := c.Unpublish(base.Add(6 * time.Minute)); err != nil {
		t.Fatalf("unpublish: %v", err)
	}
	if c.Status() != course.StatusDraft {
		t.Fatalf("status = %q, want %q", c.Status(), course.StatusDraft)
	}
	for _, ch := range c.Chapters() {
		if !ch.IsPublished() {
			t.Errorf("chapter %s lost its published state", ch.ID().String())
		}
	}

	err := c.Unpublish(base.Add(7 * time.Minute))
	wantKind(t, err, customerrors.KindConflict)
	wantCode(t, err, "course_not_published")
}

func TestPublishChapterWorksInPublishedCourse(t *testing.T) {
	c := newCourse(t)
	addChapter(t, c, "ch-1", "First", base.Add(1*time.Minute))
	if err := c.PublishChapter(mustChapterID(t, "ch-1"), base.Add(2*time.Minute)); err != nil {
		t.Fatalf("publish chapter: %v", err)
	}
	if err := c.Publish(base.Add(3 * time.Minute)); err != nil {
		t.Fatalf("publish course: %v", err)
	}

	// A new chapter cannot be added to a published course, so the only fine
	// transition is publishing an already drafted chapter. Build that state
	// by unpublishing first.
	if err := c.Unpublish(base.Add(4 * time.Minute)); err != nil {
		t.Fatalf("unpublish: %v", err)
	}
	addChapter(t, c, "ch-2", "Second", base.Add(5*time.Minute))
	if err := c.PublishChapter(mustChapterID(t, "ch-2"), base.Add(6*time.Minute)); err != nil {
		t.Fatalf("publish second chapter: %v", err)
	}
	if err := c.Publish(base.Add(7 * time.Minute)); err != nil {
		t.Fatalf("publish course again: %v", err)
	}

	err := c.PublishChapter(mustChapterID(t, "ch-1"), base.Add(8*time.Minute))
	wantKind(t, err, customerrors.KindConflict)
	wantCode(t, err, "chapter_already_published")
}

func TestUnpublishChapterNeedsDraftCourse(t *testing.T) {
	c := publishedCourse(t)

	err := c.UnpublishChapter(mustChapterID(t, "ch-1"), base.Add(6*time.Minute))
	wantKind(t, err, customerrors.KindConflict)
	wantCode(t, err, "course_not_draft")

	if err := c.Unpublish(base.Add(7 * time.Minute)); err != nil {
		t.Fatalf("unpublish course: %v", err)
	}
	if err := c.UnpublishChapter(mustChapterID(t, "ch-1"), base.Add(8*time.Minute)); err != nil {
		t.Fatalf("unpublish chapter: %v", err)
	}

	got, err := c.Chapter(mustChapterID(t, "ch-1"))
	if err != nil {
		t.Fatalf("get chapter: %v", err)
	}
	if got.Status() != chapter.StatusDraft {
		t.Errorf("chapter status = %q, want %q", got.Status(), chapter.StatusDraft)
	}

	err = c.UnpublishChapter(mustChapterID(t, "ch-1"), base.Add(9*time.Minute))
	wantKind(t, err, customerrors.KindConflict)
	wantCode(t, err, "chapter_not_published")
}

func TestChaptersReturnsCopy(t *testing.T) {
	c := newCourse(t)
	addChapter(t, c, "ch-1", "First", base.Add(1*time.Minute))

	list := c.Chapters()
	list[0] = chapter.Chapter{}

	if c.ChapterCount() != 1 {
		t.Fatalf("chapter count = %d, want 1", c.ChapterCount())
	}
	if _, err := c.Chapter(mustChapterID(t, "ch-1")); err != nil {
		t.Fatalf("course must keep its chapter: %v", err)
	}
}

func TestRenameAndSummaryInBothStates(t *testing.T) {
	c := newCourse(t)

	if err := c.Rename(mustCourseTitle(t, "Go for beginners"), base.Add(time.Minute)); err != nil {
		t.Fatalf("rename draft: %v", err)
	}
	if err := c.ChangeSummary(mustSummary(t, "New summary"), base.Add(2*time.Minute)); err != nil {
		t.Fatalf("change summary: %v", err)
	}

	addChapter(t, c, "ch-1", "First", base.Add(3*time.Minute))
	if err := c.PublishChapter(mustChapterID(t, "ch-1"), base.Add(4*time.Minute)); err != nil {
		t.Fatalf("publish chapter: %v", err)
	}
	if err := c.Publish(base.Add(5 * time.Minute)); err != nil {
		t.Fatalf("publish: %v", err)
	}

	if err := c.Rename(mustCourseTitle(t, "Go for teams"), base.Add(6*time.Minute)); err != nil {
		t.Fatalf("rename published: %v", err)
	}
	if got := c.Title().String(); got != "Go for teams" {
		t.Errorf("title = %q, want %q", got, "Go for teams")
	}

	err := c.Rename(course.Title{}, base.Add(7*time.Minute))
	wantKind(t, err, customerrors.KindInvalid)
	wantCode(t, err, "course_title_invalid")
}

func TestCourseRejectsTimeBeforeLastChange(t *testing.T) {
	c := newCourse(t)

	err := c.Rename(mustCourseTitle(t, "Late"), base.Add(-time.Minute))
	wantKind(t, err, customerrors.KindInvalid)
	wantCode(t, err, "course_timestamp_invalid")
}

func TestRestoreValidPublishedCourse(t *testing.T) {
	stored := []chapter.Chapter{
		mustStoredChapter(t, "ch-1", "First", 1, chapter.StatusPublished, base, base.Add(time.Minute)),
		mustStoredChapter(t, "ch-2", "Second", 2, chapter.StatusPublished, base, base.Add(2*time.Minute)),
	}

	c, err := course.Restore(
		mustCourseID(t, "course-1"),
		"user-1",
		mustCourseTitle(t, "Go Basics"),
		mustSummary(t, "First course"),
		course.StatusPublished,
		stored,
		base,
		base.Add(time.Hour),
	)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if !c.IsPublished() {
		t.Error("restored course must be published")
	}
	if c.ChapterCount() != 2 {
		t.Fatalf("chapter count = %d, want 2", c.ChapterCount())
	}
	if got := ids(t, c); !equalStrings(got, []string{"ch-1", "ch-2"}) {
		t.Errorf("order = %v, want [ch-1 ch-2]", got)
	}
}

func mustStoredChapter(t *testing.T, id, title string, position int, status chapter.Status, createdAt, updatedAt time.Time) chapter.Chapter {
	t.Helper()
	ch, err := chapter.Restore(
		mustChapterID(t, id),
		mustChapterTitle(t, title),
		mustPosition(t, position),
		status,
		createdAt,
		updatedAt,
	)
	if err != nil {
		t.Fatalf("restore chapter %s: %v", id, err)
	}
	return ch
}

func TestRestoreRejectsInvalidState(t *testing.T) {
	published := func(t *testing.T, id string, position int) chapter.Chapter {
		return mustStoredChapter(t, id, "Published", position, chapter.StatusPublished, base, base)
	}
	draft := func(t *testing.T, id string, position int) chapter.Chapter {
		return mustStoredChapter(t, id, "Draft", position, chapter.StatusDraft, base, base)
	}

	tests := []struct {
		name     string
		status   course.Status
		chapters []chapter.Chapter
		created  time.Time
		updated  time.Time
		kind     customerrors.Kind
		code     string
	}{
		{
			name:   "unknown course status",
			status: course.Status("archived"),
			kind:   customerrors.KindInternal,
			code:   "course_invalid_state",
		},
		{
			name:     "duplicate chapter ids",
			status:   course.StatusDraft,
			chapters: []chapter.Chapter{published(t, "ch-1", 1), published(t, "ch-1", 2)},
			kind:     customerrors.KindInternal,
			code:     "chapter_duplicate",
		},
		{
			name:     "gap in positions",
			status:   course.StatusDraft,
			chapters: []chapter.Chapter{published(t, "ch-1", 1), published(t, "ch-2", 3)},
			kind:     customerrors.KindInternal,
			code:     "chapter_order_invalid",
		},
		{
			name:     "positions start at two",
			status:   course.StatusDraft,
			chapters: []chapter.Chapter{published(t, "ch-1", 2)},
			kind:     customerrors.KindInternal,
			code:     "chapter_order_invalid",
		},
		{
			name:     "published course without chapters",
			status:   course.StatusPublished,
			chapters: nil,
			kind:     customerrors.KindInternal,
			code:     "course_invalid_state",
		},
		{
			name:     "published course with draft chapter",
			status:   course.StatusPublished,
			chapters: []chapter.Chapter{published(t, "ch-1", 1), draft(t, "ch-2", 2)},
			kind:     customerrors.KindInternal,
			code:     "course_invalid_state",
		},
		{
			name:     "zero value chapter",
			status:   course.StatusDraft,
			chapters: []chapter.Chapter{{}},
			kind:     customerrors.KindInternal,
			code:     "course_invalid_state",
		},
		{
			name:    "updated before created",
			status:  course.StatusDraft,
			created: base,
			updated: base.Add(-time.Hour),
			kind:    customerrors.KindInvalid,
			code:    "course_timestamp_invalid",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			created := tt.created
			updated := tt.updated
			if created.IsZero() && updated.IsZero() {
				created, updated = base, base.Add(time.Hour)
			}

			_, err := course.Restore(
				mustCourseID(t, "course-1"),
				"user-1",
				mustCourseTitle(t, "Go Basics"),
				mustSummary(t, ""),
				tt.status,
				tt.chapters,
				created,
				updated,
			)
			wantKind(t, err, tt.kind)
			wantCode(t, err, tt.code)
		})
	}
}

func TestRestoreRejectsZeroTimestamps(t *testing.T) {
	_, err := course.Restore(
		mustCourseID(t, "course-1"),
		"user-1",
		mustCourseTitle(t, "Go Basics"),
		mustSummary(t, ""),
		course.StatusDraft,
		nil,
		time.Time{},
		time.Time{},
	)
	wantKind(t, err, customerrors.KindInvalid)
	wantCode(t, err, "course_timestamp_invalid")
}

func TestRestoreRejectsBadIdentifiers(t *testing.T) {
	_, err := course.Restore(course.ID{}, "user-1", mustCourseTitle(t, "Go"), mustSummary(t, ""), course.StatusDraft, nil, base, base)
	wantKind(t, err, customerrors.KindInvalid)
	wantCode(t, err, "course_id_invalid")

	_, err = course.Restore(mustCourseID(t, "course-1"), "user-1", course.Title{}, mustSummary(t, ""), course.StatusDraft, nil, base, base)
	wantKind(t, err, customerrors.KindInvalid)
	wantCode(t, err, "course_title_invalid")
}
