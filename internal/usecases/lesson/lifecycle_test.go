package lesson_test

import (
	"context"
	"testing"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
	lessonuc "github.com/seplatform/backend/internal/usecases/lesson"
)

func TestAuthorLifecycleAndPublicVisibility(t *testing.T) {
	ctx := context.Background()
	author, _, _, reader := newFixture(t)
	view := createDraftLesson(t, author)
	view = makeReady(t, author, view)
	id := view.ID

	// A draft never reaches the public reader.
	_, err := reader.GetPublished(ctx, inbound.GetPublicLessonInput{LessonID: id})
	wantCode(t, err, customerrors.KindNotFound, "lesson_not_found")
	list, err := reader.ListPublishedByChapter(ctx, inbound.ListPublicLessonsByChapterInput{CourseID: "course-1", ChapterID: "chapter-1"})
	if err != nil || list.Total != 0 || len(list.Items) != 0 {
		t.Fatalf("public list before publish = %+v error=%v, want empty", list, err)
	}

	// Publish version 1.
	view, err = author.SubmitForReview(ctx, inbound.SubmitLessonVersionInput{Actor: authorActor, LessonID: id, TargetVersion: 1, ExpectedVersion: view.Version})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if view.Versions[0].Status != "in_review" {
		t.Fatalf("status = %q, want in_review", view.Versions[0].Status)
	}

	// A version in review cannot be edited.
	_, err = author.UpdateDraftContent(ctx, inbound.UpdateLessonDraftContentInput{Actor: authorActor, LessonID: id, TargetVersion: 1, Title: strp("Edit"), ExpectedVersion: view.Version})
	if err == nil {
		t.Fatal("expected an error when editing a version in review")
	}

	view, err = author.Approve(ctx, inbound.ApproveLessonVersionInput{Actor: authorActor, LessonID: id, TargetVersion: 1, ExpectedVersion: view.Version})
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	if view.Versions[0].Status != "approved" || view.CurrentPublishedVersion != nil {
		t.Fatalf("after approve: status=%q published=%v, want approved and not yet published", view.Versions[0].Status, view.CurrentPublishedVersion)
	}

	view, err = author.Publish(ctx, inbound.PublishLessonVersionInput{Actor: authorActor, LessonID: id, TargetVersion: 1, ExpectedVersion: view.Version})
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if view.CurrentPublishedVersion == nil || *view.CurrentPublishedVersion != 1 {
		t.Fatalf("current published version = %v, want 1", view.CurrentPublishedVersion)
	}

	// A student now sees version 1 and no review data.
	public, err := reader.GetPublished(ctx, inbound.GetPublicLessonInput{LessonID: id})
	if err != nil {
		t.Fatalf("public get: %v", err)
	}
	if public.PublishedVersion != 1 || public.Title != "Interfaces" || public.Introduction != "Intro" {
		t.Fatalf("public lesson = %+v, want version 1 content", public)
	}
	list, err = reader.ListPublishedByChapter(ctx, inbound.ListPublicLessonsByChapterInput{CourseID: "course-1", ChapterID: "chapter-1"})
	if err != nil || list.Total != 1 || len(list.Items) != 1 || list.Items[0].Title != "Interfaces" {
		t.Fatalf("public list = %+v error=%v, want one lesson titled Interfaces", list, err)
	}

	// A new draft from the published version changes the author view only.
	view, err = author.CreateDraft(ctx, inbound.CreateLessonDraftInput{Actor: authorActor, LessonID: id, ExpectedVersion: view.Version})
	if err != nil {
		t.Fatalf("create draft: %v", err)
	}
	if len(view.Versions) != 2 || view.Versions[1].Status != "draft" || view.Versions[1].Number != 2 {
		t.Fatalf("versions after create draft = %+v, want a draft version 2", view.Versions)
	}
	view, err = author.UpdateDraftContent(ctx, inbound.UpdateLessonDraftContentInput{
		Actor: authorActor, LessonID: id, TargetVersion: 2, Title: strp("Interfaces v2 draft"), Introduction: strp("New intro"), ExpectedVersion: view.Version,
	})
	if err != nil {
		t.Fatalf("edit draft v2: %v", err)
	}
	public, err = reader.GetPublished(ctx, inbound.GetPublicLessonInput{LessonID: id})
	if err != nil {
		t.Fatalf("public get while v2 is draft: %v", err)
	}
	if public.PublishedVersion != 1 || public.Title != "Interfaces" || public.Introduction != "Intro" {
		t.Fatalf("public lesson during v2 draft = %+v, want version 1 only", public)
	}

	// Review rules: a rejection needs a reason; a rejected version can go
	// back to draft and be submitted again.
	view, err = author.SubmitForReview(ctx, inbound.SubmitLessonVersionInput{Actor: authorActor, LessonID: id, TargetVersion: 2, ExpectedVersion: view.Version})
	if err != nil {
		t.Fatalf("submit v2: %v", err)
	}
	_, err = author.Reject(ctx, inbound.RejectLessonVersionInput{Actor: authorActor, LessonID: id, TargetVersion: 2, Reason: "", ExpectedVersion: view.Version})
	wantCode(t, err, customerrors.KindInvalid, "lesson_rejection_reason_invalid")

	view, err = author.Reject(ctx, inbound.RejectLessonVersionInput{Actor: authorActor, LessonID: id, TargetVersion: 2, Reason: "Add an example", ExpectedVersion: view.Version})
	if err != nil {
		t.Fatalf("reject v2: %v", err)
	}
	v2 := versionByNumber(t, view, 2)
	if v2.Status != "rejected" || v2.RejectionReason != "Add an example" {
		t.Fatalf("v2 after reject = %+v, want rejected with reason", v2)
	}
	view, err = author.ReturnToDraft(ctx, inbound.ReturnLessonVersionToDraftInput{Actor: authorActor, LessonID: id, TargetVersion: 2, ExpectedVersion: view.Version})
	if err != nil {
		t.Fatalf("return to draft: %v", err)
	}
	if v2 = versionByNumber(t, view, 2); v2.Status != "draft" || v2.RejectionReason != "" {
		t.Fatalf("v2 after return = %+v, want draft with the reason cleared", v2)
	}

	view, err = author.SubmitForReview(ctx, inbound.SubmitLessonVersionInput{Actor: authorActor, LessonID: id, TargetVersion: 2, ExpectedVersion: view.Version})
	if err != nil {
		t.Fatalf("re-submit v2: %v", err)
	}
	view, err = author.Approve(ctx, inbound.ApproveLessonVersionInput{Actor: authorActor, LessonID: id, TargetVersion: 2, ExpectedVersion: view.Version})
	if err != nil {
		t.Fatalf("approve v2: %v", err)
	}
	view, err = author.Publish(ctx, inbound.PublishLessonVersionInput{Actor: authorActor, LessonID: id, TargetVersion: 2, ExpectedVersion: view.Version})
	if err != nil {
		t.Fatalf("publish v2: %v", err)
	}
	if view.CurrentPublishedVersion == nil || *view.CurrentPublishedVersion != 2 {
		t.Fatalf("current published version = %v, want 2", view.CurrentPublishedVersion)
	}

	// The public reader returns version 2 only, without the rejection reason
	// or the older version.
	public, err = reader.GetPublished(ctx, inbound.GetPublicLessonInput{LessonID: id})
	if err != nil {
		t.Fatalf("public get v2: %v", err)
	}
	if public.PublishedVersion != 2 || public.Title != "Interfaces v2 draft" || public.Introduction != "New intro" {
		t.Fatalf("public lesson after publish v2 = %+v, want version 2 content", public)
	}

	// The author list shows both versions and the published pointer, with the
	// aggregate version for the next mutation.
	listView, err := author.ListByChapter(ctx, inbound.ListLessonsByChapterInput{Actor: authorActor, CourseID: "course-1", ChapterID: "chapter-1"})
	if err != nil {
		t.Fatalf("author list: %v", err)
	}
	if listView.Total != 1 || len(listView.Items) != 1 {
		t.Fatalf("author list = %+v, want 1 item", listView)
	}
	item := listView.Items[0]
	if len(item.VersionNumbers) != 2 || item.VersionNumbers[0] != 1 || item.VersionNumbers[1] != 2 {
		t.Fatalf("version numbers = %v, want [1 2]", item.VersionNumbers)
	}
	if item.CurrentPublishedVersion == nil || *item.CurrentPublishedVersion != 2 {
		t.Fatalf("list published pointer = %v, want 2", item.CurrentPublishedVersion)
	}
	if item.Version != view.Version {
		t.Fatalf("list version = %d, want %d", item.Version, view.Version)
	}
}

func TestAuthorListHidesDraftOnlyAndUnpublishedLessons(t *testing.T) {
	ctx := context.Background()
	author, _, _, reader := newFixture(t)

	// Published lesson and a draft-only lesson in the same chapter.
	publishedView := createDraftLesson(t, author)
	publishedView = makeReady(t, author, publishedView)
	view, err := author.SubmitForReview(ctx, inbound.SubmitLessonVersionInput{Actor: authorActor, LessonID: publishedView.ID, TargetVersion: 1, ExpectedVersion: publishedView.Version})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	view, err = author.Approve(ctx, inbound.ApproveLessonVersionInput{Actor: authorActor, LessonID: publishedView.ID, TargetVersion: 1, ExpectedVersion: view.Version})
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	if _, err := author.Publish(ctx, inbound.PublishLessonVersionInput{Actor: authorActor, LessonID: publishedView.ID, TargetVersion: 1, ExpectedVersion: view.Version}); err != nil {
		t.Fatalf("publish: %v", err)
	}
	createDraftLesson(t, author)

	authorList, err := author.ListByChapter(ctx, inbound.ListLessonsByChapterInput{Actor: authorActor, CourseID: "course-1", ChapterID: "chapter-1"})
	if err != nil {
		t.Fatalf("author list: %v", err)
	}
	if authorList.Total != 2 || len(authorList.Items) != 2 {
		t.Fatalf("author list = %d items of %d, want both lessons", len(authorList.Items), authorList.Total)
	}

	publicList, err := reader.ListPublishedByChapter(ctx, inbound.ListPublicLessonsByChapterInput{CourseID: "course-1", ChapterID: "chapter-1"})
	if err != nil {
		t.Fatalf("public list: %v", err)
	}
	if publicList.Total != 1 || len(publicList.Items) != 1 || publicList.Items[0].ID != publishedView.ID {
		t.Fatalf("public list = %+v, want only the published lesson", publicList)
	}

	// Paging and page size bounds are applied in the use case.
	paged, err := author.ListByChapter(ctx, inbound.ListLessonsByChapterInput{Actor: authorActor, CourseID: "course-1", ChapterID: "chapter-1", Page: 2, PageSize: 1})
	if err != nil {
		t.Fatalf("author paged list: %v", err)
	}
	if paged.Page != 2 || paged.PageSize != 1 || len(paged.Items) != 1 || paged.Total != 2 {
		t.Fatalf("paged list = %+v, want page 2 of 2 with one item", paged)
	}
	clamped, err := author.ListByChapter(ctx, inbound.ListLessonsByChapterInput{Actor: authorActor, CourseID: "course-1", ChapterID: "chapter-1", PageSize: 1000})
	if err != nil {
		t.Fatalf("clamped list: %v", err)
	}
	if clamped.PageSize != 100 || clamped.Page != 1 {
		t.Fatalf("clamped page/page size = %d/%d, want 1/100", clamped.Page, clamped.PageSize)
	}
}

func TestAuthorVersionOpValidation(t *testing.T) {
	ctx := context.Background()
	author, _, _, _ := newFixture(t)
	view := createDraftLesson(t, author)

	// Publishing a draft fails through the domain rule.
	_, err := author.Publish(ctx, inbound.PublishLessonVersionInput{Actor: authorActor, LessonID: view.ID, TargetVersion: 1, ExpectedVersion: view.Version})
	if err == nil {
		t.Fatal("expected an error when publishing a draft version")
	}

	// A missing version number is refused.
	_, err = author.SubmitForReview(ctx, inbound.SubmitLessonVersionInput{Actor: authorActor, LessonID: view.ID, TargetVersion: 0, ExpectedVersion: view.Version})
	wantCode(t, err, customerrors.KindInvalid, "lesson_version_number_invalid")

	// A stale aggregate version is refused.
	_, err = author.SubmitForReview(ctx, inbound.SubmitLessonVersionInput{Actor: authorActor, LessonID: view.ID, TargetVersion: 1, ExpectedVersion: view.Version + 1})
	wantCode(t, err, customerrors.KindConflict, "lesson_conflict")

	// A missing lesson is hidden as not found.
	_, err = author.SubmitForReview(ctx, inbound.SubmitLessonVersionInput{Actor: authorActor, LessonID: "no-such-lesson", TargetVersion: 1, ExpectedVersion: 1})
	wantCode(t, err, customerrors.KindNotFound, "lesson_not_found")
}

func TestPublicReaderRejectsInvalidIDs(t *testing.T) {
	ctx := context.Background()
	_, _, _, reader := newFixture(t)

	_, err := reader.GetPublished(ctx, inbound.GetPublicLessonInput{LessonID: ""})
	wantCode(t, err, customerrors.KindInvalid, "lesson_id_invalid")
	_, err = reader.ListPublishedByChapter(ctx, inbound.ListPublicLessonsByChapterInput{CourseID: "", ChapterID: "chapter-1"})
	wantCode(t, err, customerrors.KindInvalid, "course_id_invalid")
	_, err = reader.ListPublishedByChapter(ctx, inbound.ListPublicLessonsByChapterInput{CourseID: "course-1", ChapterID: ""})
	wantCode(t, err, customerrors.KindInvalid, "lesson_chapter_id_invalid")
	_, err = reader.GetPublished(ctx, inbound.GetPublicLessonInput{LessonID: "missing"})
	wantCode(t, err, customerrors.KindNotFound, "lesson_not_found")
}

func versionByNumber(t *testing.T, view inbound.LessonDetailView, number int) inbound.LessonVersionView {
	t.Helper()
	for _, v := range view.Versions {
		if v.Number == number {
			return v
		}
	}
	t.Fatalf("version %d is missing from %+v", number, view.Versions)
	return inbound.LessonVersionView{}
}

// makeReady adds one objective, one section and one block, so the draft
// version can pass the submission checks.
func makeReady(t *testing.T, author *lessonuc.Author, view inbound.LessonDetailView) inbound.LessonDetailView {
	t.Helper()
	ctx := context.Background()
	var err error
	view, err = author.AddObjective(ctx, inbound.AddLessonObjectiveInput{
		Actor: authorActor, LessonID: view.ID, TargetVersion: 1, Description: "Explain interfaces", Level: "understand", ExpectedVersion: view.Version,
	})
	if err != nil {
		t.Fatalf("add objective: %v", err)
	}
	view, err = author.AddSection(ctx, inbound.AddLessonSectionInput{
		Actor: authorActor, LessonID: view.ID, TargetVersion: 1, Title: "Overview", ExpectedVersion: view.Version,
	})
	if err != nil {
		t.Fatalf("add section: %v", err)
	}
	view, err = author.AddBlock(ctx, inbound.AddLessonBlockInput{
		Actor: authorActor, LessonID: view.ID, TargetVersion: 1, SectionID: view.Versions[0].Sections[0].ID, BlockType: "text", Content: "Interfaces name behaviour.",
		ExpectedVersion: view.Version,
	})
	if err != nil {
		t.Fatalf("add block: %v", err)
	}
	return view
}
