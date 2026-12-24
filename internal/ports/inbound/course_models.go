package inbound

import "time"

// The models in this file are the input and output of the course use cases.
// They are plain data: strings, numbers and times. They hold no domain
// entity, no JSON tag and no database tag. Inbound adapters map their own
// transport format to and from these models.

// Actor is the verified caller of a course use case. It is embedded in every
// course input, so the use case can check the author role and the ownership
// of the course. Handlers fill it from the verified identity.

type actorInput = Identity

// CreateCourseInput starts a new draft course owned by the caller.
type CreateCourseInput struct {
	Actor   actorInput
	Title   string
	Summary string
}

// ListCoursesInput asks for one page of the caller's own courses. A page
// number below 1 and a page size of 0 use the application defaults.
type ListCoursesInput struct {
	Actor    actorInput
	Page     int
	PageSize int
}

// GetCourseInput asks for one course owned by the caller.
type GetCourseInput struct {
	Actor    actorInput
	CourseID string
}

// UpdateCourseDetailsInput changes the title and the summary of a course.
// A nil field keeps the current value. At least one field must be set.
// ExpectedVersion is the aggregate version the caller last read; a missing
// or stale value is refused.
type UpdateCourseDetailsInput struct {
	Actor           actorInput
	CourseID        string
	Title           *string
	Summary         *string
	ExpectedVersion int64
}

// AddChapterInput appends a draft chapter to a draft course.
type AddChapterInput struct {
	Actor           actorInput
	CourseID        string
	Title           string
	ExpectedVersion int64
}

// RenameChapterInput changes one chapter title.
type RenameChapterInput struct {
	Actor           actorInput
	CourseID        string
	ChapterID       string
	Title           string
	ExpectedVersion int64
}

// MoveChapterInput moves one chapter to a new position in its course.
type MoveChapterInput struct {
	Actor           actorInput
	CourseID        string
	ChapterID       string
	Position        int
	ExpectedVersion int64
}

// RemoveChapterInput deletes one chapter from a draft course.
type RemoveChapterInput struct {
	Actor           actorInput
	CourseID        string
	ChapterID       string
	ExpectedVersion int64
}

// PublishChapterInput publishes one chapter.
type PublishChapterInput struct {
	Actor           actorInput
	CourseID        string
	ChapterID       string
	ExpectedVersion int64
}

// UnpublishChapterInput returns one chapter to draft.
type UnpublishChapterInput struct {
	Actor           actorInput
	CourseID        string
	ChapterID       string
	ExpectedVersion int64
}

// PublishCourseInput publishes one course.
type PublishCourseInput struct {
	Actor           actorInput
	CourseID        string
	ExpectedVersion int64
}

// UnpublishCourseInput returns one course to draft.
type UnpublishCourseInput struct {
	Actor           actorInput
	CourseID        string
	ExpectedVersion int64
}

// ChapterView is one chapter as the client sees it.
type ChapterView struct {
	ID        string
	Title     string
	Position  int
	Status    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CourseDetailView is one course with all of its chapters, in course order.
// Version is the aggregate version the client must send back on a mutation.
type CourseDetailView struct {
	ID        string
	Title     string
	Summary   string
	Status    string
	Version   int64
	Chapters  []ChapterView
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CourseListItem is one row of a course list. It holds no chapter list.
// Version is the aggregate version of the listed course.
type CourseListItem struct {
	ID           string
	Title        string
	Summary      string
	Status       string
	Version      int64
	ChapterCount int
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// CourseList is one page of courses.
type CourseList struct {
	Items    []CourseListItem
	Total    int
	Page     int
	PageSize int
}
