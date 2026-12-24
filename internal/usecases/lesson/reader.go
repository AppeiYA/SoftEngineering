package lesson

import (
	"context"
	"errors"

	domaincourse "github.com/seplatform/backend/internal/domain/course"
	domainlesson "github.com/seplatform/backend/internal/domain/lesson"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

// PublicReader holds the student read operations for published lessons.
type PublicReader struct {
	lessons outbound.PublishedLessonReader
}

var _ inbound.LessonPublicReader = (*PublicReader)(nil)

// NewPublicReader builds the public lesson reader around the published-only
// outbound port.
func NewPublicReader(lessons outbound.PublishedLessonReader) *PublicReader {
	return &PublicReader{lessons: lessons}
}

// ListPublishedByChapter returns one page of published lessons of a chapter
// in a published course. Drafts and old versions never appear in the list.
func (r *PublicReader) ListPublishedByChapter(ctx context.Context, in inbound.ListPublicLessonsByChapterInput) (inbound.PublicLessonList, error) {
	courseID, err := domaincourse.NewID(in.CourseID)
	if err != nil {
		return inbound.PublicLessonList{}, err
	}
	chapterID, err := domainlesson.NewChapterID(in.ChapterID)
	if err != nil {
		return inbound.PublicLessonList{}, err
	}

	page, pageSize := paging(in.Page, in.PageSize)
	items, total, err := r.lessons.ListPublishedByChapter(
		ctx,
		courseID.String(),
		chapterID,
		outbound.LessonFilter{Limit: pageSize, Offset: (page - 1) * pageSize},
	)
	if err != nil {
		return inbound.PublicLessonList{}, customerrors.Wrap(err, customerrors.KindInternal, "lesson_list_failed", "lessons could not be listed")
	}

	out := make([]inbound.PublicLessonListItem, 0, len(items))
	for _, stored := range items {
		if stored.Lesson == nil {
			continue
		}
		current, ok := stored.Lesson.CurrentPublishedVersion()
		if !ok {
			continue
		}
		out = append(out, inbound.PublicLessonListItem{
			ID:        stored.Lesson.ID().String(),
			Title:     current.Title().String(),
			Position:  stored.Lesson.Position().Int(),
			UpdatedAt: current.UpdatedAt(),
		})
	}
	return inbound.PublicLessonList{Items: out, Total: total, Page: page, PageSize: pageSize}, nil
}

// GetPublished returns one published lesson with its current published
// version only. A missing lesson and an unpublished lesson both become
// lesson_not_found.
func (r *PublicReader) GetPublished(ctx context.Context, in inbound.GetPublicLessonInput) (inbound.PublicLessonDetailView, error) {
	id, err := domainlesson.NewID(in.LessonID)
	if err != nil {
		return inbound.PublicLessonDetailView{}, err
	}
	stored, err := r.lessons.FindPublishedByID(ctx, id)
	if err != nil {
		if errors.Is(err, outbound.ErrLessonNotFound) {
			return inbound.PublicLessonDetailView{}, customerrors.NotFound("lesson_not_found", "lesson was not found")
		}
		return inbound.PublicLessonDetailView{}, customerrors.Wrap(err, customerrors.KindInternal, "lesson_load_failed", "lesson could not be loaded")
	}
	view, ok := publicDetailView(stored)
	if !ok {
		return inbound.PublicLessonDetailView{}, customerrors.NotFound("lesson_not_found", "lesson was not found")
	}
	return view, nil
}
