// Package chapter holds the Chapter entity of a course, its identifier and
// its value objects.
//
// A chapter has no reference to its course. The course package owns the
// chapter list and enforces ordering and publication rules, so a chapter
// change always goes through the course. This package imports only the
// standard library and internal/shared/customerrors. It has no JSON or
// database tags and no framework code.
package chapter

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/seplatform/backend/internal/shared/customerrors"
)

const (
	maxIDRunes    = 100
	maxTitleRunes = 200
)

// ID identifies one chapter.
type ID struct {
	value string
}

// NewID builds a chapter ID. The value is trimmed and must be 1 to 100
// characters long.
func NewID(raw string) (ID, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxIDRunes {
		return ID{}, customerrors.Invalid("chapter_id_invalid", "chapter id must be 1 to 100 characters")
	}
	return ID{value: value}, nil
}

// String returns the raw value.
func (id ID) String() string { return id.value }

// IsZero reports whether the ID is not set.
func (id ID) IsZero() bool { return id.value == "" }

// Equals compares two IDs.
func (id ID) Equals(other ID) bool { return id.value == other.value }

// Title is the name of a chapter. It is distinct from a course title, even
// though the rules are the same today.
type Title struct {
	value string
}

// NewTitle builds a chapter title. The value is trimmed and must be 1 to 200
// characters long.
func NewTitle(raw string) (Title, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxTitleRunes {
		return Title{}, customerrors.Invalid("chapter_title_invalid", "chapter title must be 1 to 200 characters")
	}
	return Title{value: value}, nil
}

// String returns the raw value.
func (t Title) String() string { return t.value }

// IsZero reports whether the title is not set.
func (t Title) IsZero() bool { return t.value == "" }

// Position is the place of a chapter in its course. It starts at 1.
type Position int

// NewPosition builds a position. A position must be 1 or more.
func NewPosition(n int) (Position, error) {
	if n < 1 {
		return 0, customerrors.Invalid("chapter_position_invalid", "chapter position must be 1 or more")
	}
	return Position(n), nil
}

// Int returns the position as a plain number.
func (p Position) Int() int { return int(p) }

// Status is the publication state of a chapter.
type Status string

const (
	// StatusDraft means the chapter is not ready for students.
	StatusDraft Status = "draft"
	// StatusPublished means the chapter is ready for students.
	StatusPublished Status = "published"
)

// IsValid reports whether the status is a known value.
func (s Status) IsValid() bool {
	return s == StatusDraft || s == StatusPublished
}

// Chapter is one chapter of a course. It is a value: its methods return a new
// chapter instead of changing it in place. The fields are private so a
// chapter cannot be broken from outside this package.
type Chapter struct {
	id        ID
	title     Title
	position  Position
	status    Status
	createdAt time.Time
	updatedAt time.Time
}

// New builds a draft chapter.
func New(id ID, title Title, position Position, now time.Time) (Chapter, error) {
	if id.IsZero() {
		return Chapter{}, customerrors.Invalid("chapter_id_invalid", "chapter id must be set")
	}
	if title.IsZero() {
		return Chapter{}, customerrors.Invalid("chapter_title_invalid", "chapter title must be set")
	}
	if _, err := NewPosition(position.Int()); err != nil {
		return Chapter{}, err
	}
	if now.IsZero() {
		return Chapter{}, customerrors.Invalid("chapter_timestamp_invalid", "chapter create time must be set")
	}

	return Chapter{
		id:        id,
		title:     title,
		position:  position,
		status:    StatusDraft,
		createdAt: now.UTC(),
		updatedAt: now.UTC(),
	}, nil
}

// Restore rebuilds a chapter from stored data. It checks every rule, so bad
// stored data cannot enter the domain.
func Restore(id ID, title Title, position Position, status Status, createdAt, updatedAt time.Time) (Chapter, error) {
	if id.IsZero() {
		return Chapter{}, customerrors.Invalid("chapter_id_invalid", "chapter id must be set")
	}
	if title.IsZero() {
		return Chapter{}, customerrors.Invalid("chapter_title_invalid", "chapter title must be set")
	}
	if _, err := NewPosition(position.Int()); err != nil {
		return Chapter{}, err
	}
	if !status.IsValid() {
		return Chapter{}, customerrors.Internal("chapter_invalid_state", "chapter status is not known")
	}
	if err := validateTimes(createdAt, updatedAt); err != nil {
		return Chapter{}, err
	}

	return Chapter{
		id:        id,
		title:     title,
		position:  position,
		status:    status,
		createdAt: createdAt.UTC(),
		updatedAt: updatedAt.UTC(),
	}, nil
}

// ID returns the identity of the chapter.
func (c Chapter) ID() ID { return c.id }

// Title returns the title of the chapter.
func (c Chapter) Title() Title { return c.title }

// Position returns the place of the chapter in the course.
func (c Chapter) Position() Position { return c.position }

// Status returns the publication state.
func (c Chapter) Status() Status { return c.status }

// IsPublished reports whether the chapter is published.
func (c Chapter) IsPublished() bool { return c.status == StatusPublished }

// CreatedAt returns the create time.
func (c Chapter) CreatedAt() time.Time { return c.createdAt }

// UpdatedAt returns the last change time.
func (c Chapter) UpdatedAt() time.Time { return c.updatedAt }

// Rename returns a copy with a new title. A rename is allowed in both states.
func (c Chapter) Rename(title Title, now time.Time) (Chapter, error) {
	if title.IsZero() {
		return Chapter{}, customerrors.Invalid("chapter_title_invalid", "chapter title must be set")
	}
	if err := c.validateChangeTime(now); err != nil {
		return Chapter{}, err
	}

	next := c
	next.title = title
	next.updatedAt = now.UTC()
	return next, nil
}

// MoveTo returns a copy at a new position. The course keeps the positions
// unique and contiguous, so call it through the course.
func (c Chapter) MoveTo(position Position, now time.Time) (Chapter, error) {
	if _, err := NewPosition(position.Int()); err != nil {
		return Chapter{}, err
	}
	if err := c.validateChangeTime(now); err != nil {
		return Chapter{}, err
	}

	next := c
	next.position = position
	next.updatedAt = now.UTC()
	return next, nil
}

// Publish returns a published copy. A chapter may be published while its
// course is still a draft. The course prevents the opposite case.
func (c Chapter) Publish(now time.Time) (Chapter, error) {
	if c.status == StatusPublished {
		return Chapter{}, customerrors.Conflict("chapter_already_published", "chapter is already published")
	}
	if err := c.validateChangeTime(now); err != nil {
		return Chapter{}, err
	}

	next := c
	next.status = StatusPublished
	next.updatedAt = now.UTC()
	return next, nil
}

// Unpublish returns a draft copy.
//
// The course rejects this change while the course itself is published,
// because a published course must not hold an unpublished chapter. Do this
// through the course.
func (c Chapter) Unpublish(now time.Time) (Chapter, error) {
	if c.status == StatusDraft {
		return Chapter{}, customerrors.Conflict("chapter_not_published", "chapter is not published")
	}
	if err := c.validateChangeTime(now); err != nil {
		return Chapter{}, err
	}

	next := c
	next.status = StatusDraft
	next.updatedAt = now.UTC()
	return next, nil
}

func (c Chapter) validateChangeTime(now time.Time) error {
	if now.IsZero() {
		return customerrors.Invalid("chapter_timestamp_invalid", "chapter change time must be set")
	}
	if now.UTC().Before(c.updatedAt) {
		return customerrors.Invalid("chapter_timestamp_invalid", "chapter change time is before the last change")
	}
	return nil
}

func validateTimes(createdAt, updatedAt time.Time) error {
	if createdAt.IsZero() || updatedAt.IsZero() {
		return customerrors.Invalid("chapter_timestamp_invalid", "chapter times must be set")
	}
	if updatedAt.Before(createdAt) {
		return customerrors.Invalid("chapter_timestamp_invalid", "chapter change time is before the create time")
	}
	return nil
}
