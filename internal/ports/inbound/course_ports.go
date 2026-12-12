package inbound

import "context"

// This file holds one interface per course use case. Inbound adapters depend
// on these interfaces, so a handler takes only the operation it needs.
//
// Every chapter operation takes a course ID. Course is the aggregate root, so
// there is no chapter port and no chapter repository.

// CourseCreator creates a draft course.
type CourseCreator interface {
	Create(ctx context.Context, in CreateCourseInput) (CourseDetailView, error)
}

// CourseLister returns one page of courses.
type CourseLister interface {
	List(ctx context.Context, in ListCoursesInput) (CourseList, error)
}

// CourseGetter returns one course with its chapters.
type CourseGetter interface {
	Get(ctx context.Context, in GetCourseInput) (CourseDetailView, error)
}

// CourseDetailsUpdater changes the title and the summary of a course.
type CourseDetailsUpdater interface {
	UpdateDetails(ctx context.Context, in UpdateCourseDetailsInput) (CourseDetailView, error)
}

// ChapterAdder appends a chapter to a draft course.
type ChapterAdder interface {
	AddChapter(ctx context.Context, in AddChapterInput) (CourseDetailView, error)
}

// ChapterRenamer changes one chapter title.
type ChapterRenamer interface {
	RenameChapter(ctx context.Context, in RenameChapterInput) (CourseDetailView, error)
}

// ChapterMover moves one chapter to a new position.
type ChapterMover interface {
	MoveChapter(ctx context.Context, in MoveChapterInput) (CourseDetailView, error)
}

// ChapterRemover deletes one chapter from a draft course.
type ChapterRemover interface {
	RemoveChapter(ctx context.Context, in RemoveChapterInput) (CourseDetailView, error)
}

// ChapterPublisher publishes one chapter.
type ChapterPublisher interface {
	PublishChapter(ctx context.Context, in PublishChapterInput) (CourseDetailView, error)
}

// ChapterUnpublisher returns one chapter to draft.
type ChapterUnpublisher interface {
	UnpublishChapter(ctx context.Context, in UnpublishChapterInput) (CourseDetailView, error)
}

// CoursePublisher publishes one course.
type CoursePublisher interface {
	Publish(ctx context.Context, in PublishCourseInput) (CourseDetailView, error)
}

// CourseUnpublisher returns one course to draft.
type CourseUnpublisher interface {
	Unpublish(ctx context.Context, in UnpublishCourseInput) (CourseDetailView, error)
}
