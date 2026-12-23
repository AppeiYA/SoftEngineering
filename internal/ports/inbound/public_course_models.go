package inbound

import "time"

// The models in this file are the input and output of the public catalog use
// cases. They are plain data: strings, numbers and times. They hold no draft
// field, no version and no JSON or database tag. The public views only carry
// data that a student may see.

// ListPublicCoursesInput asks for one page of published courses. A page
// number below 1 and a page size of 0 use the application defaults. There is
// no status field: the public read port only returns published courses.
type ListPublicCoursesInput struct {
	Page     int
	PageSize int
}

// GetPublicCourseInput asks for one published course.
type GetPublicCourseInput struct {
	CourseID string
}

// PublicCourseListItem is one row of the public course list.
type PublicCourseListItem struct {
	ID           string
	Title        string
	Summary      string
	ChapterCount int
	UpdatedAt    time.Time
}

// PublicCourseList is one page of published courses.
type PublicCourseList struct {
	Items    []PublicCourseListItem
	Total    int
	Page     int
	PageSize int
}

// PublicChapterView is one chapter of a published course. It holds no draft
// state and no timestamps.
type PublicChapterView struct {
	ID       string
	Title    string
	Position int
}

// PublicCourseDetailView is one published course with its chapters in course
// order.
type PublicCourseDetailView struct {
	ID        string
	Title     string
	Summary   string
	Chapters  []PublicChapterView
	UpdatedAt time.Time
}
