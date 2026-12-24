package inbound

import "context"

// LessonAuthor is the author management port for lessons. Every operation
// checks the author role and course ownership in the use cases. Mutations
// need the expected aggregate version.
type LessonAuthor interface {
	Create(ctx context.Context, in CreateLessonInput) (LessonDetailView, error)
	UpdateDraftContent(ctx context.Context, in UpdateLessonDraftContentInput) (LessonDetailView, error)

	AddObjective(ctx context.Context, in AddLessonObjectiveInput) (LessonDetailView, error)
	UpdateObjective(ctx context.Context, in UpdateLessonObjectiveInput) (LessonDetailView, error)
	RemoveObjective(ctx context.Context, in RemoveLessonObjectiveInput) (LessonDetailView, error)

	AddSection(ctx context.Context, in AddLessonSectionInput) (LessonDetailView, error)
	RenameSection(ctx context.Context, in RenameLessonSectionInput) (LessonDetailView, error)
	MoveSection(ctx context.Context, in MoveLessonSectionInput) (LessonDetailView, error)
	RemoveSection(ctx context.Context, in RemoveLessonSectionInput) (LessonDetailView, error)

	AddBlock(ctx context.Context, in AddLessonBlockInput) (LessonDetailView, error)
	UpdateBlock(ctx context.Context, in UpdateLessonBlockInput) (LessonDetailView, error)
	MoveBlock(ctx context.Context, in MoveLessonBlockInput) (LessonDetailView, error)
	RemoveBlock(ctx context.Context, in RemoveLessonBlockInput) (LessonDetailView, error)

	SubmitForReview(ctx context.Context, in SubmitLessonVersionInput) (LessonDetailView, error)
	Approve(ctx context.Context, in ApproveLessonVersionInput) (LessonDetailView, error)
	Reject(ctx context.Context, in RejectLessonVersionInput) (LessonDetailView, error)
	ReturnToDraft(ctx context.Context, in ReturnLessonVersionToDraftInput) (LessonDetailView, error)
	Publish(ctx context.Context, in PublishLessonVersionInput) (LessonDetailView, error)
	CreateDraft(ctx context.Context, in CreateLessonDraftInput) (LessonDetailView, error)

	Get(ctx context.Context, in GetLessonInput) (LessonDetailView, error)
	ListByChapter(ctx context.Context, in ListLessonsByChapterInput) (LessonList, error)
}

// LessonPublicReader is the student read port for published lessons. Draft
// visibility is a property of the outbound reader, not a parameter.
type LessonPublicReader interface {
	ListPublishedByChapter(ctx context.Context, in ListPublicLessonsByChapterInput) (PublicLessonList, error)
	GetPublished(ctx context.Context, in GetPublicLessonInput) (PublicLessonDetailView, error)
}
