// Package course holds the Course entity, its value objects and the aggregate
// rules for chapters, ordering and publication.
//
// Course is the aggregate root. Chapters are added, moved, removed and
// published only through a course. The package imports only the standard
// library, the chapter package and internal/shared/customerrors. It has no
// JSON or database tags and no framework code.
package course

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/seplatform/backend/internal/domain/chapter"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

const (
	maxIDRunes      = 100
	maxOwnerRunes   = 100
	maxTitleRunes   = 200
	maxSummaryRunes = 2000
)

// NewOwnerID validates the internal user ID of the author who owns a course.
// The value is trimmed and must be 1 to 100 characters long.
func NewOwnerID(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxOwnerRunes {
		return "", customerrors.Invalid("course_owner_invalid", "course owner must be 1 to 100 characters")
	}
	return value, nil
}

// ID identifies one course.
type ID struct {
	value string
}

// NewID builds a course ID. The value is trimmed and must be 1 to 100
// characters long.
func NewID(raw string) (ID, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxIDRunes {
		return ID{}, customerrors.Invalid("course_id_invalid", "course id must be 1 to 100 characters")
	}
	return ID{value: value}, nil
}

// String returns the raw value.
func (id ID) String() string { return id.value }

// IsZero reports whether the ID is not set.
func (id ID) IsZero() bool { return id.value == "" }

// Equals compares two IDs.
func (id ID) Equals(other ID) bool { return id.value == other.value }

// Title is the name of a course. It is a separate concept from a chapter
// title, even though the rules are the same today.
type Title struct {
	value string
}

// NewTitle builds a course title. The value is trimmed and must be 1 to 200
// characters long.
func NewTitle(raw string) (Title, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxTitleRunes {
		return Title{}, customerrors.Invalid("course_title_invalid", "course title must be 1 to 200 characters")
	}
	return Title{value: value}, nil
}

// String returns the raw value.
func (t Title) String() string { return t.value }

// IsZero reports whether the title is not set.
func (t Title) IsZero() bool { return t.value == "" }

// Summary is the short description of a course. It may be empty.
type Summary struct {
	value string
}

// NewSummary builds a summary. The value is trimmed and must be at most 2000
// characters long.
func NewSummary(raw string) (Summary, error) {
	value := strings.TrimSpace(raw)
	if utf8.RuneCountInString(value) > maxSummaryRunes {
		return Summary{}, customerrors.Invalid("course_summary_too_long", "course summary must be at most 2000 characters")
	}
	return Summary{value: value}, nil
}

// String returns the raw value.
func (s Summary) String() string { return s.value }

// Status is the publication state of a course.
type Status string

const (
	// StatusDraft means the course is not visible to students.
	StatusDraft Status = "draft"
	// StatusPublished means the course is visible to students.
	StatusPublished Status = "published"
)

// IsValid reports whether the status is a known value.
func (s Status) IsValid() bool {
	return s == StatusDraft || s == StatusPublished
}

// Course is the aggregate root. The fields are private, so all changes go
// through the methods that check the rules.
type Course struct {
	id        ID
	ownerID   string
	title     Title
	summary   Summary
	status    Status
	chapters  []chapter.Chapter
	createdAt time.Time
	updatedAt time.Time
}

// New builds an empty draft course owned by the author with the given
// internal user ID.
func New(id ID, ownerID string, title Title, summary Summary, now time.Time) (*Course, error) {
	if id.IsZero() {
		return nil, customerrors.Invalid("course_id_invalid", "course id must be set")
	}
	owner, err := NewOwnerID(ownerID)
	if err != nil {
		return nil, err
	}
	if title.IsZero() {
		return nil, customerrors.Invalid("course_title_invalid", "course title must be set")
	}
	if _, err := NewSummary(summary.String()); err != nil {
		return nil, err
	}
	if now.IsZero() {
		return nil, customerrors.Invalid("course_timestamp_invalid", "course create time must be set")
	}

	return &Course{
		id:        id,
		ownerID:   owner,
		title:     title,
		summary:   summary,
		status:    StatusDraft,
		chapters:  []chapter.Chapter{},
		createdAt: now.UTC(),
		updatedAt: now.UTC(),
	}, nil
}

// Restore rebuilds a course from stored data and checks every aggregate rule:
// known statuses, unique chapter IDs, unique and contiguous positions from 1
// to N, ordered timestamps, and a published course that has at least one
// chapter and only published chapters. Bad stored data is rejected.
//
// ownerID may be empty for rows stored before ownership existed. Such rows
// belong to no author and are not visible on the author path.
func Restore(
	id ID,
	ownerID string,
	title Title,
	summary Summary,
	status Status,
	chapters []chapter.Chapter,
	createdAt, updatedAt time.Time,
) (*Course, error) {
	if id.IsZero() {
		return nil, customerrors.Invalid("course_id_invalid", "course id must be set")
	}
	owner := strings.TrimSpace(ownerID)
	if owner != "" {
		if _, err := NewOwnerID(owner); err != nil {
			return nil, err
		}
	}
	if title.IsZero() {
		return nil, customerrors.Invalid("course_title_invalid", "course title must be set")
	}
	if _, err := NewSummary(summary.String()); err != nil {
		return nil, err
	}
	if !status.IsValid() {
		return nil, customerrors.Internal("course_invalid_state", "course status is not known")
	}
	if err := validateTimes(createdAt, updatedAt); err != nil {
		return nil, err
	}

	stored := make([]chapter.Chapter, len(chapters))
	copy(stored, chapters)

	seen := make(map[string]struct{}, len(stored))
	for i, ch := range stored {
		if err := checkStoredChapter(ch); err != nil {
			return nil, err
		}
		if _, exists := seen[ch.ID().String()]; exists {
			return nil, customerrors.Internal("chapter_duplicate", "stored course has a duplicate chapter id")
		}
		seen[ch.ID().String()] = struct{}{}

		if ch.Position().Int() != i+1 {
			return nil, customerrors.Internal("chapter_order_invalid", "stored chapters must have contiguous positions from 1")
		}
	}

	if status == StatusPublished {
		if len(stored) == 0 {
			return nil, customerrors.Internal("course_invalid_state", "a published course needs at least one chapter")
		}
		for _, ch := range stored {
			if !ch.IsPublished() {
				return nil, customerrors.Internal("course_invalid_state", "a published course cannot hold an unpublished chapter")
			}
		}
	}

	return &Course{
		id:        id,
		ownerID:   owner,
		title:     title,
		summary:   summary,
		status:    status,
		chapters:  stored,
		createdAt: createdAt.UTC(),
		updatedAt: updatedAt.UTC(),
	}, nil
}

func checkStoredChapter(ch chapter.Chapter) error {
	if ch.ID().IsZero() {
		return customerrors.Internal("course_invalid_state", "stored course has a chapter without an id")
	}
	if !ch.Status().IsValid() {
		return customerrors.Internal("course_invalid_state", "stored course has a chapter with an unknown status")
	}
	if err := validateTimes(ch.CreatedAt(), ch.UpdatedAt()); err != nil {
		return err
	}
	return nil
}

// ID returns the identity of the course.
func (c *Course) ID() ID { return c.id }

// OwnerID returns the internal user ID of the author who owns the course. It
// is empty only for rows stored before ownership existed.
func (c *Course) OwnerID() string { return c.ownerID }

// IsOwnedBy reports whether the course belongs to the given internal user
// ID. An unowned course belongs to nobody.
func (c *Course) IsOwnedBy(userID string) bool {
	return c.ownerID != "" && c.ownerID == strings.TrimSpace(userID)
}

// Title returns the title of the course.
func (c *Course) Title() Title { return c.title }

// Summary returns the short description.
func (c *Course) Summary() Summary { return c.summary }

// Status returns the publication state.
func (c *Course) Status() Status { return c.status }

// IsPublished reports whether the course is published.
func (c *Course) IsPublished() bool { return c.status == StatusPublished }

// CreatedAt returns the create time.
func (c *Course) CreatedAt() time.Time { return c.createdAt }

// UpdatedAt returns the last change time.
func (c *Course) UpdatedAt() time.Time { return c.updatedAt }

// Chapters returns a copy of the chapter list in course order.
func (c *Course) Chapters() []chapter.Chapter {
	out := make([]chapter.Chapter, len(c.chapters))
	copy(out, c.chapters)
	return out
}

// ChapterCount returns the number of chapters.
func (c *Course) ChapterCount() int { return len(c.chapters) }

// Chapter returns one chapter by ID.
func (c *Course) Chapter(id chapter.ID) (chapter.Chapter, error) {
	i := c.indexOf(id)
	if i < 0 {
		return chapter.Chapter{}, chapterNotFound(id)
	}
	return c.chapters[i], nil
}

// Rename changes the title. This works in both states.
func (c *Course) Rename(title Title, now time.Time) error {
	if title.IsZero() {
		return customerrors.Invalid("course_title_invalid", "course title must be set")
	}
	if err := c.validateChangeTime(now); err != nil {
		return err
	}

	c.title = title
	c.updatedAt = now.UTC()
	return nil
}

// ChangeSummary changes the summary. This works in both states.
func (c *Course) ChangeSummary(summary Summary, now time.Time) error {
	if _, err := NewSummary(summary.String()); err != nil {
		return err
	}
	if err := c.validateChangeTime(now); err != nil {
		return err
	}

	c.summary = summary
	c.updatedAt = now.UTC()
	return nil
}

// AddChapter appends a draft chapter at the end of the list. The course must
// be a draft.
func (c *Course) AddChapter(id chapter.ID, title chapter.Title, now time.Time) (chapter.Chapter, error) {
	if err := c.validateChangeTime(now); err != nil {
		return chapter.Chapter{}, err
	}
	if err := c.requireDraft(); err != nil {
		return chapter.Chapter{}, err
	}
	if c.indexOf(id) >= 0 {
		return chapter.Chapter{}, customerrors.Conflict("chapter_already_exists", "this chapter id is already used in the course")
	}

	position, err := chapter.NewPosition(len(c.chapters) + 1)
	if err != nil {
		return chapter.Chapter{}, err
	}
	added, err := chapter.New(id, title, position, now)
	if err != nil {
		return chapter.Chapter{}, err
	}

	c.chapters = append(c.chapters, added)
	c.updatedAt = now.UTC()
	return added, nil
}

// RenameChapter changes one chapter title. This works in both states, like
// Rename, because a title is not a structural change.
func (c *Course) RenameChapter(id chapter.ID, title chapter.Title, now time.Time) error {
	if err := c.validateChangeTime(now); err != nil {
		return err
	}
	i := c.indexOf(id)
	if i < 0 {
		return chapterNotFound(id)
	}

	renamed, err := c.chapters[i].Rename(title, now)
	if err != nil {
		return err
	}

	c.chapters[i] = renamed
	c.updatedAt = now.UTC()
	return nil
}

// MoveChapter moves a chapter to a new position and shifts the others. The
// course must be a draft.
func (c *Course) MoveChapter(id chapter.ID, position chapter.Position, now time.Time) error {
	if err := c.validateChangeTime(now); err != nil {
		return err
	}
	if err := c.requireDraft(); err != nil {
		return err
	}
	from := c.indexOf(id)
	if from < 0 {
		return chapterNotFound(id)
	}
	to := position.Int()
	if to > len(c.chapters) {
		return customerrors.Invalid("chapter_position_invalid", "chapter position is outside the chapter list")
	}
	if from == to-1 {
		c.updatedAt = now.UTC()
		return nil
	}

	reordered := make([]chapter.Chapter, 0, len(c.chapters))
	for i, ch := range c.chapters {
		if i == from {
			continue
		}
		reordered = append(reordered, ch)
	}
	reordered = append(reordered, chapter.Chapter{})
	copy(reordered[to:], reordered[to-1:])
	reordered[to-1] = c.chapters[from]

	if err := renumber(reordered, now); err != nil {
		return err
	}

	c.chapters = reordered
	c.updatedAt = now.UTC()
	return nil
}

// RemoveChapter deletes a chapter and closes the gap in the positions. The
// course must be a draft.
func (c *Course) RemoveChapter(id chapter.ID, now time.Time) error {
	if err := c.validateChangeTime(now); err != nil {
		return err
	}
	if err := c.requireDraft(); err != nil {
		return err
	}
	from := c.indexOf(id)
	if from < 0 {
		return chapterNotFound(id)
	}

	shorter := make([]chapter.Chapter, 0, len(c.chapters)-1)
	shorter = append(shorter, c.chapters[:from]...)
	shorter = append(shorter, c.chapters[from+1:]...)

	if err := renumber(shorter, now); err != nil {
		return err
	}

	c.chapters = shorter
	c.updatedAt = now.UTC()
	return nil
}

// PublishChapter publishes one chapter. This works while the course is a
// draft or published, because a published course never holds a draft
// chapter.
func (c *Course) PublishChapter(id chapter.ID, now time.Time) error {
	if err := c.validateChangeTime(now); err != nil {
		return err
	}
	i := c.indexOf(id)
	if i < 0 {
		return chapterNotFound(id)
	}

	published, err := c.chapters[i].Publish(now)
	if err != nil {
		return err
	}

	c.chapters[i] = published
	c.updatedAt = now.UTC()
	return nil
}

// UnpublishChapter returns one chapter to draft. The course must be a draft
// first, because a published course must not hold an unpublished chapter.
func (c *Course) UnpublishChapter(id chapter.ID, now time.Time) error {
	if err := c.validateChangeTime(now); err != nil {
		return err
	}
	if err := c.requireDraft(); err != nil {
		return err
	}
	i := c.indexOf(id)
	if i < 0 {
		return chapterNotFound(id)
	}

	drafted, err := c.chapters[i].Unpublish(now)
	if err != nil {
		return err
	}

	c.chapters[i] = drafted
	c.updatedAt = now.UTC()
	return nil
}

// Publish publishes the course. It needs at least one chapter and every
// chapter must be published.
func (c *Course) Publish(now time.Time) error {
	if err := c.validateChangeTime(now); err != nil {
		return err
	}
	if c.status == StatusPublished {
		return customerrors.Conflict("course_already_published", "course is already published")
	}
	if len(c.chapters) == 0 {
		return customerrors.Conflict("course_empty", "course needs at least one chapter before it can be published")
	}
	for _, ch := range c.chapters {
		if !ch.IsPublished() {
			return customerrors.Conflict("chapter_not_published", "all chapters must be published before the course can be published")
		}
	}

	c.status = StatusPublished
	c.updatedAt = now.UTC()
	return nil
}

// Unpublish returns the course to draft. The chapters keep their state.
func (c *Course) Unpublish(now time.Time) error {
	if err := c.validateChangeTime(now); err != nil {
		return err
	}
	if c.status == StatusDraft {
		return customerrors.Conflict("course_not_published", "course is not published")
	}

	c.status = StatusDraft
	c.updatedAt = now.UTC()
	return nil
}

func (c *Course) requireDraft() error {
	if c.status != StatusDraft {
		return customerrors.Conflict("course_not_draft", "unpublish the course before you change its structure")
	}
	return nil
}

func (c *Course) validateChangeTime(now time.Time) error {
	if now.IsZero() {
		return customerrors.Invalid("course_timestamp_invalid", "course change time must be set")
	}
	if now.UTC().Before(c.updatedAt) {
		return customerrors.Invalid("course_timestamp_invalid", "course change time is before the last change")
	}
	return nil
}

func (c *Course) indexOf(id chapter.ID) int {
	for i, ch := range c.chapters {
		if ch.ID().Equals(id) {
			return i
		}
	}
	return -1
}

func chapterNotFound(id chapter.ID) error {
	return customerrors.NotFound("chapter_not_found", "chapter "+id.String()+" is not part of this course")
}

func renumber(chapters []chapter.Chapter, now time.Time) error {
	for i := range chapters {
		want := i + 1
		if chapters[i].Position().Int() == want {
			continue
		}
		position, err := chapter.NewPosition(want)
		if err != nil {
			return err
		}
		moved, err := chapters[i].MoveTo(position, now)
		if err != nil {
			return err
		}
		chapters[i] = moved
	}
	return nil
}

func validateTimes(createdAt, updatedAt time.Time) error {
	if createdAt.IsZero() || updatedAt.IsZero() {
		return customerrors.Invalid("course_timestamp_invalid", "course times must be set")
	}
	if updatedAt.Before(createdAt) {
		return customerrors.Invalid("course_timestamp_invalid", "course change time is before the create time")
	}
	return nil
}
