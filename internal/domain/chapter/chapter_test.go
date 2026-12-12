package chapter_test

import (
	"strings"
	"testing"
	"time"

	"github.com/seplatform/backend/internal/domain/chapter"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

var base = time.Date(2026, time.December, 12, 10, 0, 0, 0, time.UTC)

func mustID(t *testing.T, raw string) chapter.ID {
	t.Helper()
	id, err := chapter.NewID(raw)
	if err != nil {
		t.Fatalf("build id: %v", err)
	}
	return id
}

func mustTitle(t *testing.T, raw string) chapter.Title {
	t.Helper()
	title, err := chapter.NewTitle(raw)
	if err != nil {
		t.Fatalf("build title: %v", err)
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

func newChapter(t *testing.T) chapter.Chapter {
	t.Helper()
	ch, err := chapter.New(mustID(t, "chapter-1"), mustTitle(t, "  Getting started  "), mustPosition(t, 1), base)
	if err != nil {
		t.Fatalf("new chapter: %v", err)
	}
	return ch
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

func TestNewChapter(t *testing.T) {
	ch := newChapter(t)

	if ch.ID().String() != "chapter-1" {
		t.Errorf("id = %q, want %q", ch.ID().String(), "chapter-1")
	}
	if ch.Title().String() != "Getting started" {
		t.Errorf("title = %q, want trimmed %q", ch.Title().String(), "Getting started")
	}
	if ch.Position().Int() != 1 {
		t.Errorf("position = %d, want 1", ch.Position().Int())
	}
	if ch.Status() != chapter.StatusDraft {
		t.Errorf("status = %q, want %q", ch.Status(), chapter.StatusDraft)
	}
	if ch.IsPublished() {
		t.Error("new chapter must not be published")
	}
	if !ch.CreatedAt().Equal(base) || !ch.UpdatedAt().Equal(base) {
		t.Errorf("times = %v/%v, want %v", ch.CreatedAt(), ch.UpdatedAt(), base)
	}
}

func TestNewChapterRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name string
		run  func() error
		code string
	}{
		{
			name: "blank id",
			run: func() error {
				_, err := chapter.NewID("   ")
				return err
			},
			code: "chapter_id_invalid",
		},
		{
			name: "id too long",
			run: func() error {
				_, err := chapter.NewID(strings.Repeat("a", 101))
				return err
			},
			code: "chapter_id_invalid",
		},
		{
			name: "blank title",
			run: func() error {
				_, err := chapter.NewTitle("  ")
				return err
			},
			code: "chapter_title_invalid",
		},
		{
			name: "title too long",
			run: func() error {
				_, err := chapter.NewTitle(strings.Repeat("a", 201))
				return err
			},
			code: "chapter_title_invalid",
		},
		{
			name: "position zero",
			run: func() error {
				_, err := chapter.NewPosition(0)
				return err
			},
			code: "chapter_position_invalid",
		},
		{
			name: "position negative",
			run: func() error {
				_, err := chapter.NewPosition(-2)
				return err
			},
			code: "chapter_position_invalid",
		},
		{
			name: "zero time",
			run: func() error {
				_, err := chapter.New(mustID(t, "chapter-1"), mustTitle(t, "Intro"), mustPosition(t, 1), time.Time{})
				return err
			},
			code: "chapter_timestamp_invalid",
		},
		{
			name: "zero id",
			run: func() error {
				_, err := chapter.New(chapter.ID{}, mustTitle(t, "Intro"), mustPosition(t, 1), base)
				return err
			},
			code: "chapter_id_invalid",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.run()
			wantKind(t, err, customerrors.KindInvalid)
			wantCode(t, err, tt.code)
		})
	}
}

func TestChapterPublishAndUnpublish(t *testing.T) {
	ch := newChapter(t)

	published, err := ch.Publish(base.Add(time.Minute))
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if !published.IsPublished() {
		t.Fatal("chapter must be published")
	}
	if !published.UpdatedAt().Equal(base.Add(time.Minute)) {
		t.Errorf("updated at = %v, want %v", published.UpdatedAt(), base.Add(time.Minute))
	}
	if ch.IsPublished() {
		t.Error("publish must return a copy, the original must stay a draft")
	}

	if _, err := published.Publish(base.Add(2 * time.Minute)); err == nil {
		t.Fatal("publishing twice must fail")
	} else {
		wantKind(t, err, customerrors.KindConflict)
		wantCode(t, err, "chapter_already_published")
	}

	drafted, err := published.Unpublish(base.Add(3 * time.Minute))
	if err != nil {
		t.Fatalf("unpublish: %v", err)
	}
	if drafted.Status() != chapter.StatusDraft {
		t.Errorf("status = %q, want %q", drafted.Status(), chapter.StatusDraft)
	}

	if _, err := drafted.Unpublish(base.Add(4 * time.Minute)); err == nil {
		t.Fatal("unpublishing a draft must fail")
	} else {
		wantKind(t, err, customerrors.KindConflict)
		wantCode(t, err, "chapter_not_published")
	}
}

func TestChapterRename(t *testing.T) {
	ch := newChapter(t)

	renamed, err := ch.Rename(mustTitle(t, "Setup"), base.Add(time.Minute))
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if renamed.Title().String() != "Setup" {
		t.Errorf("title = %q, want %q", renamed.Title().String(), "Setup")
	}
	if ch.Title().String() != "Getting started" {
		t.Error("rename must not change the original chapter")
	}

	_, err = ch.Rename(mustTitle(t, "X"), base.Add(2*time.Minute))
	if err != nil {
		t.Fatalf("rename with valid time: %v", err)
	}

	_, err = ch.Rename(chapter.Title{}, base.Add(3*time.Minute))
	wantKind(t, err, customerrors.KindInvalid)
	wantCode(t, err, "chapter_title_invalid")
}

func TestChapterMoveTo(t *testing.T) {
	ch := newChapter(t)

	moved, err := ch.MoveTo(mustPosition(t, 3), base.Add(time.Minute))
	if err != nil {
		t.Fatalf("move: %v", err)
	}
	if moved.Position().Int() != 3 {
		t.Errorf("position = %d, want 3", moved.Position().Int())
	}

	_, err = ch.MoveTo(chapter.Position(0), base.Add(time.Minute))
	wantKind(t, err, customerrors.KindInvalid)
	wantCode(t, err, "chapter_position_invalid")
}

func TestChapterRejectsTimeBeforeLastChange(t *testing.T) {
	ch := newChapter(t)

	if _, err := ch.Publish(base.Add(time.Hour)); err != nil {
		t.Fatalf("publish: %v", err)
	}

	_, err := ch.Rename(mustTitle(t, "Late"), base.Add(-time.Minute))
	wantKind(t, err, customerrors.KindInvalid)
	wantCode(t, err, "chapter_timestamp_invalid")
}

func TestChapterRestore(t *testing.T) {
	restored, err := chapter.Restore(
		mustID(t, "chapter-1"),
		mustTitle(t, "Intro"),
		mustPosition(t, 2),
		chapter.StatusPublished,
		base,
		base.Add(time.Hour),
	)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if !restored.IsPublished() {
		t.Error("restored chapter must keep its published state")
	}
	if restored.Position().Int() != 2 {
		t.Errorf("position = %d, want 2", restored.Position().Int())
	}
}

func TestRestoreRejectsInvalidState(t *testing.T) {
	tests := []struct {
		name string
		run  func() error
		kind customerrors.Kind
	}{
		{
			name: "unknown status",
			run: func() error {
				_, err := chapter.Restore(mustID(t, "chapter-1"), mustTitle(t, "Intro"), mustPosition(t, 1), chapter.Status("archived"), base, base)
				return err
			},
			kind: customerrors.KindInternal,
		},
		{
			name: "updated before created",
			run: func() error {
				_, err := chapter.Restore(mustID(t, "chapter-1"), mustTitle(t, "Intro"), mustPosition(t, 1), chapter.StatusDraft, base, base.Add(-time.Hour))
				return err
			},
			kind: customerrors.KindInvalid,
		},
		{
			name: "zero created time",
			run: func() error {
				_, err := chapter.Restore(mustID(t, "chapter-1"), mustTitle(t, "Intro"), mustPosition(t, 1), chapter.StatusDraft, time.Time{}, time.Time{})
				return err
			},
			kind: customerrors.KindInvalid,
		},
		{
			name: "zero id",
			run: func() error {
				_, err := chapter.Restore(chapter.ID{}, mustTitle(t, "Intro"), mustPosition(t, 1), chapter.StatusDraft, base, base)
				return err
			},
			kind: customerrors.KindInvalid,
		},
		{
			name: "zero position",
			run: func() error {
				_, err := chapter.Restore(mustID(t, "chapter-1"), mustTitle(t, "Intro"), chapter.Position(0), chapter.StatusDraft, base, base)
				return err
			},
			kind: customerrors.KindInvalid,
		},
		{
			name: "zero title",
			run: func() error {
				_, err := chapter.Restore(mustID(t, "chapter-1"), chapter.Title{}, mustPosition(t, 1), chapter.StatusDraft, base, base)
				return err
			},
			kind: customerrors.KindInvalid,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wantKind(t, tt.run(), tt.kind)
		})
	}
}
