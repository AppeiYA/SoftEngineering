package inbound

import "time"

// The models in this file are the input and output of the lesson use cases.
// They are plain data with no JSON or database tag. Author models carry the
// aggregate version (Version) and every content version. Public models carry
// only the current published version and no review data.

// UpdateLessonDraftContentInput changes the title and introduction of a
// target draft version. A nil field keeps the current value.
type UpdateLessonDraftContentInput struct {
	Actor           Identity
	LessonID        string
	TargetVersion   int
	Title           *string
	Introduction    *string
	ExpectedVersion int64
}

// CreateLessonInput creates a draft lesson in a chapter of an owned course.
type CreateLessonInput struct {
	Actor        Identity
	CourseID     string
	ChapterID    string
	Title        string
	Introduction string
}

// AddLessonObjectiveInput adds a learning objective to a draft version.
type AddLessonObjectiveInput struct {
	Actor           Identity
	LessonID        string
	TargetVersion   int
	Description     string
	Level           string
	ExpectedVersion int64
}

// UpdateLessonObjectiveInput changes one learning objective of a draft version.
type UpdateLessonObjectiveInput struct {
	Actor           Identity
	LessonID        string
	TargetVersion   int
	ObjectiveID     string
	Description     string
	Level           string
	ExpectedVersion int64
}

// RemoveLessonObjectiveInput removes one learning objective of a draft version.
type RemoveLessonObjectiveInput struct {
	Actor           Identity
	LessonID        string
	TargetVersion   int
	ObjectiveID     string
	ExpectedVersion int64
}

// AddLessonSectionInput appends a section to a draft version.
type AddLessonSectionInput struct {
	Actor           Identity
	LessonID        string
	TargetVersion   int
	Title           string
	ExpectedVersion int64
}

// RenameLessonSectionInput changes one section title of a draft version.
type RenameLessonSectionInput struct {
	Actor           Identity
	LessonID        string
	TargetVersion   int
	SectionID       string
	Title           string
	ExpectedVersion int64
}

// MoveLessonSectionInput moves one section of a draft version.
type MoveLessonSectionInput struct {
	Actor           Identity
	LessonID        string
	TargetVersion   int
	SectionID       string
	Position        int
	ExpectedVersion int64
}

// RemoveLessonSectionInput removes one section of a draft version.
type RemoveLessonSectionInput struct {
	Actor           Identity
	LessonID        string
	TargetVersion   int
	SectionID       string
	ExpectedVersion int64
}

// LessonBlockMetadataInput is the metadata of one content block.
type LessonBlockMetadataInput struct {
	Language string
	Caption  string
	AltText  string
	Format   string
}

// AddLessonBlockInput appends a content block to a section of a draft version.
type AddLessonBlockInput struct {
	Actor           Identity
	LessonID        string
	TargetVersion   int
	SectionID       string
	BlockType       string
	Content         string
	Metadata        LessonBlockMetadataInput
	ExpectedVersion int64
}

// UpdateLessonBlockInput changes one content block of a draft version.
type UpdateLessonBlockInput struct {
	Actor           Identity
	LessonID        string
	TargetVersion   int
	SectionID       string
	BlockID         string
	BlockType       string
	Content         string
	Metadata        LessonBlockMetadataInput
	ExpectedVersion int64
}

// MoveLessonBlockInput moves one content block within a section of a draft
// version.
type MoveLessonBlockInput struct {
	Actor           Identity
	LessonID        string
	TargetVersion   int
	SectionID       string
	BlockID         string
	Position        int
	ExpectedVersion int64
}

// RemoveLessonBlockInput removes one content block of a draft version.
type RemoveLessonBlockInput struct {
	Actor           Identity
	LessonID        string
	TargetVersion   int
	SectionID       string
	BlockID         string
	ExpectedVersion int64
}

// SubmitLessonVersionInput submits a draft version for review.
type SubmitLessonVersionInput struct {
	Actor           Identity
	LessonID        string
	TargetVersion   int
	ExpectedVersion int64
}

// ApproveLessonVersionInput approves a version in review.
type ApproveLessonVersionInput struct {
	Actor           Identity
	LessonID        string
	TargetVersion   int
	ExpectedVersion int64
}

// RejectLessonVersionInput rejects a version in review with a reason.
type RejectLessonVersionInput struct {
	Actor           Identity
	LessonID        string
	TargetVersion   int
	Reason          string
	ExpectedVersion int64
}

// ReturnLessonVersionToDraftInput returns a rejected version to draft.
type ReturnLessonVersionToDraftInput struct {
	Actor           Identity
	LessonID        string
	TargetVersion   int
	ExpectedVersion int64
}

// PublishLessonVersionInput publishes an approved version.
type PublishLessonVersionInput struct {
	Actor           Identity
	LessonID        string
	TargetVersion   int
	ExpectedVersion int64
}

// CreateLessonDraftInput creates a new draft from the current published
// version.
type CreateLessonDraftInput struct {
	Actor           Identity
	LessonID        string
	ExpectedVersion int64
}

// GetLessonInput asks for one lesson on the author path.
type GetLessonInput struct {
	Actor    Identity
	LessonID string
}

// ListLessonsByChapterInput asks for one page of lessons of a chapter on the
// author path.
type ListLessonsByChapterInput struct {
	Actor     Identity
	CourseID  string
	ChapterID string
	Page      int
	PageSize  int
}

// GetPublicLessonInput asks for one published lesson.
type GetPublicLessonInput struct {
	LessonID string
}

// ListPublicLessonsByChapterInput asks for one page of published lessons of a
// chapter in a published course. It has no status field.
type ListPublicLessonsByChapterInput struct {
	CourseID  string
	ChapterID string
	Page      int
	PageSize  int
}

// LessonObjectiveView is one learning objective.
type LessonObjectiveView struct {
	ID          string
	Description string
	Level       string
}

// LessonBlockMetadataView is the metadata of one content block.
type LessonBlockMetadataView struct {
	Language string
	Caption  string
	AltText  string
	Format   string
}

// LessonBlockView is one content block.
type LessonBlockView struct {
	ID       string
	Type     string
	Content  string
	Position int
	Metadata LessonBlockMetadataView
}

// LessonSectionView is one section with its blocks in order.
type LessonSectionView struct {
	ID       string
	Title    string
	Position int
	Blocks   []LessonBlockView
}

// LessonVersionView is one content version with all of its nested data. It is
// for the author and reviewer path only.
type LessonVersionView struct {
	Number          int
	Title           string
	Introduction    string
	Status          string
	RejectionReason string
	Objectives      []LessonObjectiveView
	Sections        []LessonSectionView
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// LessonDetailView is one lesson on the author path: aggregate version,
// current published version and the full version history.
type LessonDetailView struct {
	ID                      string
	CourseID                string
	ChapterID               string
	Position                int
	Version                 int64
	CurrentPublishedVersion *int
	Versions                []LessonVersionView
	CreatedAt               time.Time
	UpdatedAt               time.Time
}

// LessonListItem is one row of the author lesson list. Version is the
// aggregate version the client sends back on a mutation.
type LessonListItem struct {
	ID                      string
	ChapterID               string
	Position                int
	Version                 int64
	CurrentPublishedVersion *int
	VersionNumbers          []int
	CreatedAt               time.Time
	UpdatedAt               time.Time
}

// LessonList is one page of lessons on the author path.
type LessonList struct {
	Items    []LessonListItem
	Total    int
	Page     int
	PageSize int
}

// PublicLessonListItem is one row of the public lesson list. A student sees
// no draft version, no aggregate version and no review state.
type PublicLessonListItem struct {
	ID        string
	Title     string
	Position  int
	UpdatedAt time.Time
}

// PublicLessonList is one page of published lessons.
type PublicLessonList struct {
	Items    []PublicLessonListItem
	Total    int
	Page     int
	PageSize int
}

// PublicLessonDetailView is one published lesson. It holds the current
// published version only and no rejection reason, review state or old version.
type PublicLessonDetailView struct {
	ID               string
	CourseID         string
	ChapterID        string
	Title            string
	Introduction     string
	PublishedVersion int
	Objectives       []LessonObjectiveView
	Sections         []LessonSectionView
	UpdatedAt        time.Time
}
