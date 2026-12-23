package http_test

import (
	"context"
	"testing"

	"github.com/seplatform/backend/internal/adapters/inbound/http"
	"github.com/seplatform/backend/internal/ports/inbound"
)

// fakeLessonPorts implements inbound.LessonAuthor and
// inbound.LessonPublicReader for HTTP tests. The zero value answers every
// call with an empty result. A test overrides only the function it needs.
type fakeLessonPorts struct {
	lastOp    string
	lastInput any

	create        func(context.Context, inbound.CreateLessonInput) (inbound.LessonDetailView, error)
	updateContent func(context.Context, inbound.UpdateLessonDraftContentInput) (inbound.LessonDetailView, error)
	addObjective  func(context.Context, inbound.AddLessonObjectiveInput) (inbound.LessonDetailView, error)
	updObjective  func(context.Context, inbound.UpdateLessonObjectiveInput) (inbound.LessonDetailView, error)
	rmObjective   func(context.Context, inbound.RemoveLessonObjectiveInput) (inbound.LessonDetailView, error)
	addSection    func(context.Context, inbound.AddLessonSectionInput) (inbound.LessonDetailView, error)
	renameSection func(context.Context, inbound.RenameLessonSectionInput) (inbound.LessonDetailView, error)
	moveSection   func(context.Context, inbound.MoveLessonSectionInput) (inbound.LessonDetailView, error)
	removeSection func(context.Context, inbound.RemoveLessonSectionInput) (inbound.LessonDetailView, error)
	addBlock      func(context.Context, inbound.AddLessonBlockInput) (inbound.LessonDetailView, error)
	updateBlock   func(context.Context, inbound.UpdateLessonBlockInput) (inbound.LessonDetailView, error)
	moveBlock     func(context.Context, inbound.MoveLessonBlockInput) (inbound.LessonDetailView, error)
	removeBlock   func(context.Context, inbound.RemoveLessonBlockInput) (inbound.LessonDetailView, error)
	submit        func(context.Context, inbound.SubmitLessonVersionInput) (inbound.LessonDetailView, error)
	approve       func(context.Context, inbound.ApproveLessonVersionInput) (inbound.LessonDetailView, error)
	reject        func(context.Context, inbound.RejectLessonVersionInput) (inbound.LessonDetailView, error)
	returnDraft   func(context.Context, inbound.ReturnLessonVersionToDraftInput) (inbound.LessonDetailView, error)
	publish       func(context.Context, inbound.PublishLessonVersionInput) (inbound.LessonDetailView, error)
	createDraft   func(context.Context, inbound.CreateLessonDraftInput) (inbound.LessonDetailView, error)
	get           func(context.Context, inbound.GetLessonInput) (inbound.LessonDetailView, error)
	list          func(context.Context, inbound.ListLessonsByChapterInput) (inbound.LessonList, error)
	listPublic    func(context.Context, inbound.ListPublicLessonsByChapterInput) (inbound.PublicLessonList, error)
	getPublic     func(context.Context, inbound.GetPublicLessonInput) (inbound.PublicLessonDetailView, error)
}

func (f *fakeLessonPorts) Create(ctx context.Context, in inbound.CreateLessonInput) (inbound.LessonDetailView, error) {
	f.lastOp, f.lastInput = "Create", in
	if f.create != nil {
		return f.create(ctx, in)
	}
	return inbound.LessonDetailView{}, nil
}

func (f *fakeLessonPorts) UpdateDraftContent(ctx context.Context, in inbound.UpdateLessonDraftContentInput) (inbound.LessonDetailView, error) {
	f.lastOp, f.lastInput = "UpdateDraftContent", in
	if f.updateContent != nil {
		return f.updateContent(ctx, in)
	}
	return inbound.LessonDetailView{}, nil
}

func (f *fakeLessonPorts) AddObjective(ctx context.Context, in inbound.AddLessonObjectiveInput) (inbound.LessonDetailView, error) {
	f.lastOp, f.lastInput = "AddObjective", in
	if f.addObjective != nil {
		return f.addObjective(ctx, in)
	}
	return inbound.LessonDetailView{}, nil
}

func (f *fakeLessonPorts) UpdateObjective(ctx context.Context, in inbound.UpdateLessonObjectiveInput) (inbound.LessonDetailView, error) {
	f.lastOp, f.lastInput = "UpdateObjective", in
	if f.updObjective != nil {
		return f.updObjective(ctx, in)
	}
	return inbound.LessonDetailView{}, nil
}

func (f *fakeLessonPorts) RemoveObjective(ctx context.Context, in inbound.RemoveLessonObjectiveInput) (inbound.LessonDetailView, error) {
	f.lastOp, f.lastInput = "RemoveObjective", in
	if f.rmObjective != nil {
		return f.rmObjective(ctx, in)
	}
	return inbound.LessonDetailView{}, nil
}

func (f *fakeLessonPorts) AddSection(ctx context.Context, in inbound.AddLessonSectionInput) (inbound.LessonDetailView, error) {
	f.lastOp, f.lastInput = "AddSection", in
	if f.addSection != nil {
		return f.addSection(ctx, in)
	}
	return inbound.LessonDetailView{}, nil
}

func (f *fakeLessonPorts) RenameSection(ctx context.Context, in inbound.RenameLessonSectionInput) (inbound.LessonDetailView, error) {
	f.lastOp, f.lastInput = "RenameSection", in
	if f.renameSection != nil {
		return f.renameSection(ctx, in)
	}
	return inbound.LessonDetailView{}, nil
}

func (f *fakeLessonPorts) MoveSection(ctx context.Context, in inbound.MoveLessonSectionInput) (inbound.LessonDetailView, error) {
	f.lastOp, f.lastInput = "MoveSection", in
	if f.moveSection != nil {
		return f.moveSection(ctx, in)
	}
	return inbound.LessonDetailView{}, nil
}

func (f *fakeLessonPorts) RemoveSection(ctx context.Context, in inbound.RemoveLessonSectionInput) (inbound.LessonDetailView, error) {
	f.lastOp, f.lastInput = "RemoveSection", in
	if f.removeSection != nil {
		return f.removeSection(ctx, in)
	}
	return inbound.LessonDetailView{}, nil
}

func (f *fakeLessonPorts) AddBlock(ctx context.Context, in inbound.AddLessonBlockInput) (inbound.LessonDetailView, error) {
	f.lastOp, f.lastInput = "AddBlock", in
	if f.addBlock != nil {
		return f.addBlock(ctx, in)
	}
	return inbound.LessonDetailView{}, nil
}

func (f *fakeLessonPorts) UpdateBlock(ctx context.Context, in inbound.UpdateLessonBlockInput) (inbound.LessonDetailView, error) {
	f.lastOp, f.lastInput = "UpdateBlock", in
	if f.updateBlock != nil {
		return f.updateBlock(ctx, in)
	}
	return inbound.LessonDetailView{}, nil
}

func (f *fakeLessonPorts) MoveBlock(ctx context.Context, in inbound.MoveLessonBlockInput) (inbound.LessonDetailView, error) {
	f.lastOp, f.lastInput = "MoveBlock", in
	if f.moveBlock != nil {
		return f.moveBlock(ctx, in)
	}
	return inbound.LessonDetailView{}, nil
}

func (f *fakeLessonPorts) RemoveBlock(ctx context.Context, in inbound.RemoveLessonBlockInput) (inbound.LessonDetailView, error) {
	f.lastOp, f.lastInput = "RemoveBlock", in
	if f.removeBlock != nil {
		return f.removeBlock(ctx, in)
	}
	return inbound.LessonDetailView{}, nil
}

func (f *fakeLessonPorts) SubmitForReview(ctx context.Context, in inbound.SubmitLessonVersionInput) (inbound.LessonDetailView, error) {
	f.lastOp, f.lastInput = "SubmitForReview", in
	if f.submit != nil {
		return f.submit(ctx, in)
	}
	return inbound.LessonDetailView{}, nil
}

func (f *fakeLessonPorts) Approve(ctx context.Context, in inbound.ApproveLessonVersionInput) (inbound.LessonDetailView, error) {
	f.lastOp, f.lastInput = "Approve", in
	if f.approve != nil {
		return f.approve(ctx, in)
	}
	return inbound.LessonDetailView{}, nil
}

func (f *fakeLessonPorts) Reject(ctx context.Context, in inbound.RejectLessonVersionInput) (inbound.LessonDetailView, error) {
	f.lastOp, f.lastInput = "Reject", in
	if f.reject != nil {
		return f.reject(ctx, in)
	}
	return inbound.LessonDetailView{}, nil
}

func (f *fakeLessonPorts) ReturnToDraft(ctx context.Context, in inbound.ReturnLessonVersionToDraftInput) (inbound.LessonDetailView, error) {
	f.lastOp, f.lastInput = "ReturnToDraft", in
	if f.returnDraft != nil {
		return f.returnDraft(ctx, in)
	}
	return inbound.LessonDetailView{}, nil
}

func (f *fakeLessonPorts) Publish(ctx context.Context, in inbound.PublishLessonVersionInput) (inbound.LessonDetailView, error) {
	f.lastOp, f.lastInput = "Publish", in
	if f.publish != nil {
		return f.publish(ctx, in)
	}
	return inbound.LessonDetailView{}, nil
}

func (f *fakeLessonPorts) CreateDraft(ctx context.Context, in inbound.CreateLessonDraftInput) (inbound.LessonDetailView, error) {
	f.lastOp, f.lastInput = "CreateDraft", in
	if f.createDraft != nil {
		return f.createDraft(ctx, in)
	}
	return inbound.LessonDetailView{}, nil
}

func (f *fakeLessonPorts) Get(ctx context.Context, in inbound.GetLessonInput) (inbound.LessonDetailView, error) {
	f.lastOp, f.lastInput = "Get", in
	if f.get != nil {
		return f.get(ctx, in)
	}
	return inbound.LessonDetailView{}, nil
}

func (f *fakeLessonPorts) ListByChapter(ctx context.Context, in inbound.ListLessonsByChapterInput) (inbound.LessonList, error) {
	f.lastOp, f.lastInput = "ListByChapter", in
	if f.list != nil {
		return f.list(ctx, in)
	}
	return inbound.LessonList{}, nil
}

func (f *fakeLessonPorts) ListPublishedByChapter(ctx context.Context, in inbound.ListPublicLessonsByChapterInput) (inbound.PublicLessonList, error) {
	f.lastOp, f.lastInput = "ListPublishedByChapter", in
	if f.listPublic != nil {
		return f.listPublic(ctx, in)
	}
	return inbound.PublicLessonList{}, nil
}

func (f *fakeLessonPorts) GetPublished(ctx context.Context, in inbound.GetPublicLessonInput) (inbound.PublicLessonDetailView, error) {
	f.lastOp, f.lastInput = "GetPublished", in
	if f.getPublic != nil {
		return f.getPublic(ctx, in)
	}
	return inbound.PublicLessonDetailView{}, nil
}

func newTestLessonHandler(t *testing.T) *http.LessonHandler {
	t.Helper()
	return newTestLessonHandlerWith(t, &fakeLessonPorts{})
}

func newTestLessonHandlerWith(t *testing.T, f *fakeLessonPorts) *http.LessonHandler {
	t.Helper()
	handler, err := http.NewLessonHandler(f)
	if err != nil {
		t.Fatalf("build lesson handler: %v", err)
	}
	return handler
}

func newTestPublicLessonHandler(t *testing.T) *http.PublicLessonHandler {
	t.Helper()
	return newTestPublicLessonHandlerWith(t, &fakeLessonPorts{})
}

func newTestPublicLessonHandlerWith(t *testing.T, f *fakeLessonPorts) *http.PublicLessonHandler {
	t.Helper()
	handler, err := http.NewPublicLessonHandler(f)
	if err != nil {
		t.Fatalf("build public lesson handler: %v", err)
	}
	return handler
}
