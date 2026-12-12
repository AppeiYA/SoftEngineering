package lesson

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/seplatform/backend/internal/shared/customerrors"
)

// ID identifies one lesson.
type ID struct {
	value string
}

// NewID builds a lesson ID.
func NewID(raw string) (ID, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxIDRunes {
		return ID{}, customerrors.Invalid("lesson_id_invalid", "lesson id must be 1 to 100 characters")
	}
	return ID{value: value}, nil
}

// String returns the raw value.
func (id ID) String() string { return id.value }

// IsZero reports whether the ID is not set.
func (id ID) IsZero() bool { return id.value == "" }

// Equals compares two IDs.
func (id ID) Equals(other ID) bool { return id.value == other.value }

// ChapterID identifies the parent chapter of a lesson.
// It is a local value object so the lesson package does not import chapter.
type ChapterID struct {
	value string
}

// NewChapterID builds a chapter ID reference.
func NewChapterID(raw string) (ChapterID, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxIDRunes {
		return ChapterID{}, customerrors.Invalid("lesson_chapter_id_invalid", "chapter id must be 1 to 100 characters")
	}
	return ChapterID{value: value}, nil
}

// String returns the raw value.
func (id ChapterID) String() string { return id.value }

// IsZero reports whether the ID is not set.
func (id ChapterID) IsZero() bool { return id.value == "" }

// Equals compares two IDs.
func (id ChapterID) Equals(other ChapterID) bool { return id.value == other.value }

// Position is the place of a lesson in its chapter. It starts at 1.
type Position int

// NewPosition builds a lesson position.
func NewPosition(n int) (Position, error) {
	if n < 1 {
		return 0, customerrors.Invalid("lesson_position_invalid", "lesson position must be 1 or more")
	}
	return Position(n), nil
}

// Int returns the position as a plain number.
func (p Position) Int() int { return int(p) }

// Lesson is the aggregate root for lesson content and version history.
type Lesson struct {
	id               ID
	chapterID        ChapterID
	position         Position
	versions         []LessonVersion
	publishedVersion VersionNumber
	hasPublished     bool
	createdAt        time.Time
	updatedAt        time.Time
}

// NewLesson creates a lesson and its initial draft version (version 1).
func NewLesson(id ID, chapterID ChapterID, position Position, title VersionTitle, introduction Introduction, now time.Time) (*Lesson, error) {
	if id.IsZero() {
		return nil, customerrors.Invalid("lesson_id_invalid", "lesson id must be set")
	}
	if chapterID.IsZero() {
		return nil, customerrors.Invalid("lesson_chapter_id_invalid", "chapter id must be set")
	}
	if _, err := NewPosition(position.Int()); err != nil {
		return nil, err
	}
	if now.IsZero() {
		return nil, customerrors.Invalid("lesson_timestamp_invalid", "lesson create time must be set")
	}
	v1, err := NewVersionNumber(1)
	if err != nil {
		return nil, err
	}
	initial, err := NewLessonVersion(v1, title, introduction, now)
	if err != nil {
		return nil, err
	}
	return &Lesson{
		id:        id,
		chapterID: chapterID,
		position:  position,
		versions:  []LessonVersion{initial},
		createdAt: now.UTC(),
		updatedAt: now.UTC(),
	}, nil
}

// Restore rebuilds a lesson from stored data and validates its invariants.
func Restore(
	id ID,
	chapterID ChapterID,
	position Position,
	versions []LessonVersion,
	publishedVersion *VersionNumber,
	createdAt, updatedAt time.Time,
) (*Lesson, error) {
	if id.IsZero() {
		return nil, customerrors.Internal("lesson_invalid_state", "stored lesson id must be set")
	}
	if chapterID.IsZero() {
		return nil, customerrors.Internal("lesson_invalid_state", "stored lesson chapter id must be set")
	}
	if _, err := NewPosition(position.Int()); err != nil {
		return nil, customerrors.Internal("lesson_invalid_state", "stored lesson position must be 1 or more")
	}
	if err := validateTimes(createdAt, updatedAt); err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		return nil, customerrors.Internal("lesson_invalid_state", "stored lesson must have at least one version")
	}

	stored := make([]LessonVersion, len(versions))
	copy(stored, versions)
	activeCount := 0
	seen := make(map[int]struct{}, len(stored))
	for i, v := range stored {
		n := v.Number().Int()
		if _, exists := seen[n]; exists {
			return nil, customerrors.Internal("lesson_version_duplicate", "stored lesson has a duplicate version number")
		}
		seen[n] = struct{}{}
		if n != i+1 {
			return nil, customerrors.Internal("lesson_version_number_invalid", "stored lesson versions must be contiguous starting at 1")
		}
		if v.isActiveCandidate() {
			activeCount++
		}
		if v.CreatedAt().Before(createdAt.UTC()) {
			return nil, customerrors.Internal("lesson_timestamp_invalid", "stored lesson version create time is before lesson create time")
		}
	}
	if activeCount > 1 {
		return nil, customerrors.Internal("lesson_version_invalid_state", "stored lesson has more than one active candidate version")
	}

	var pv VersionNumber
	hasPublished := false
	if publishedVersion != nil {
		pv = *publishedVersion
		hasPublished = true
		if _, err := NewVersionNumber(pv.Int()); err != nil {
			return nil, customerrors.Internal("lesson_version_invalid_state", "stored published version number is invalid")
		}
		idx := pv.Int() - 1
		if idx < 0 || idx >= len(stored) {
			return nil, customerrors.Internal("lesson_version_invalid_state", "stored published version does not exist")
		}
		if !stored[idx].IsPublished() {
			return nil, customerrors.Internal("lesson_version_invalid_state", "stored current published version is not published")
		}
		// ensure no other version is marked as published? all published versions are history; only current published version pointer matters.
		// but versions with status published are allowed in history; however current pointer must point to one of them.
		// Also check that no published version exists after? not required, but pointer defines current.
	} else {
		// no current published version; ensure no version claims published? Actually published versions may exist in history only if pointer points.
		// But if there is no pointer, having a published-status version is inconsistent.
		for _, v := range stored {
			if v.IsPublished() {
				return nil, customerrors.Internal("lesson_version_invalid_state", "stored lesson has a published version but no current published version")
			}
		}
	}

	// If there is a published pointer, versions marked published are historical+current; that's allowed.
	// But versions not equal to current published version must not be "current published" - status can still be published as history.
	// Our model uses status Published for published versions; that's fine.

	return &Lesson{
		id:               id,
		chapterID:        chapterID,
		position:         position,
		versions:         stored,
		publishedVersion: pv,
		hasPublished:     hasPublished,
		createdAt:        createdAt.UTC(),
		updatedAt:        updatedAt.UTC(),
	}, nil
}

// ID returns the lesson ID.
func (l *Lesson) ID() ID { return l.id }

// ChapterID returns the parent chapter ID.
func (l *Lesson) ChapterID() ChapterID { return l.chapterID }

// Position returns the lesson position.
func (l *Lesson) Position() Position { return l.position }

// CreatedAt returns the create time.
func (l *Lesson) CreatedAt() time.Time { return l.createdAt }

// UpdatedAt returns the last change time.
func (l *Lesson) UpdatedAt() time.Time { return l.updatedAt }

// Versions returns a copy of the version history.
func (l *Lesson) Versions() []LessonVersion {
	out := make([]LessonVersion, len(l.versions))
	copy(out, l.versions)
	return out
}

// CurrentPublishedVersion returns the currently published version, if any.
func (l *Lesson) CurrentPublishedVersion() (LessonVersion, bool) {
	if !l.hasPublished {
		return LessonVersion{}, false
	}
	idx := l.publishedVersion.Int() - 1
	if idx < 0 || idx >= len(l.versions) {
		return LessonVersion{}, false
	}
	return l.versions[idx], true
}

// Version returns a version by number.
func (l *Lesson) Version(number VersionNumber) (LessonVersion, error) {
	v, _, err := l.versionByNumber(number)
	return v, err
}

func (l *Lesson) versionByNumber(number VersionNumber) (LessonVersion, int, error) {
	idx := number.Int() - 1
	if idx < 0 || idx >= len(l.versions) {
		return LessonVersion{}, -1, customerrors.NotFound("lesson_version_not_found", "lesson version was not found")
	}
	return l.versions[idx], idx, nil
}

func (l *Lesson) activeCandidateIndex() (int, bool) {
	for i, v := range l.versions {
		if v.isActiveCandidate() {
			return i, true
		}
	}
	return -1, false
}

func (l *Lesson) validateChangeTime(now time.Time) error {
	if now.IsZero() {
		return customerrors.Invalid("lesson_timestamp_invalid", "lesson change time must be set")
	}
	if now.UTC().Before(l.updatedAt) {
		return customerrors.Invalid("lesson_timestamp_invalid", "lesson change time is before the last change")
	}
	return nil
}

func validateTimes(createdAt, updatedAt time.Time) error {
	if createdAt.IsZero() || updatedAt.IsZero() {
		return customerrors.Invalid("lesson_timestamp_invalid", "lesson times must be set")
	}
	if updatedAt.UTC().Before(createdAt.UTC()) {
		return customerrors.Invalid("lesson_timestamp_invalid", "lesson update time is before the create time")
	}
	return nil
}
