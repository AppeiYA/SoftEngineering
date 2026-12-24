package lesson

import (
	"context"

	domainlesson "github.com/seplatform/backend/internal/domain/lesson"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// SubmitForReview submits a draft version for review.
func (a *Author) SubmitForReview(ctx context.Context, in inbound.SubmitLessonVersionInput) (inbound.LessonDetailView, error) {
	stored, number, err := a.loadForVersionOp(ctx, in.Actor, in.LessonID, in.TargetVersion, in.ExpectedVersion)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := stored.Lesson.SubmitForReview(number, changeTime(a.clock)); err != nil {
		return inbound.LessonDetailView{}, err
	}
	return a.saveAndView(ctx, stored)
}

// Approve approves a version in review.
func (a *Author) Approve(ctx context.Context, in inbound.ApproveLessonVersionInput) (inbound.LessonDetailView, error) {
	stored, number, err := a.loadForVersionOp(ctx, in.Actor, in.LessonID, in.TargetVersion, in.ExpectedVersion)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := stored.Lesson.ApproveVersion(number, changeTime(a.clock)); err != nil {
		return inbound.LessonDetailView{}, err
	}
	return a.saveAndView(ctx, stored)
}

// Reject rejects a version in review with a non-empty reason.
func (a *Author) Reject(ctx context.Context, in inbound.RejectLessonVersionInput) (inbound.LessonDetailView, error) {
	stored, number, err := a.loadForVersionOp(ctx, in.Actor, in.LessonID, in.TargetVersion, in.ExpectedVersion)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	reason, err := domainlesson.NewRejectionReason(in.Reason)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := stored.Lesson.RejectVersion(number, reason, changeTime(a.clock)); err != nil {
		return inbound.LessonDetailView{}, err
	}
	return a.saveAndView(ctx, stored)
}

// ReturnToDraft returns a rejected version to draft.
func (a *Author) ReturnToDraft(ctx context.Context, in inbound.ReturnLessonVersionToDraftInput) (inbound.LessonDetailView, error) {
	stored, number, err := a.loadForVersionOp(ctx, in.Actor, in.LessonID, in.TargetVersion, in.ExpectedVersion)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := stored.Lesson.ReturnRejectedVersionToDraft(number, changeTime(a.clock)); err != nil {
		return inbound.LessonDetailView{}, err
	}
	return a.saveAndView(ctx, stored)
}

// Publish publishes an approved version and makes it the current published
// version.
func (a *Author) Publish(ctx context.Context, in inbound.PublishLessonVersionInput) (inbound.LessonDetailView, error) {
	stored, number, err := a.loadForVersionOp(ctx, in.Actor, in.LessonID, in.TargetVersion, in.ExpectedVersion)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := stored.Lesson.PublishApprovedVersion(number, changeTime(a.clock)); err != nil {
		return inbound.LessonDetailView{}, err
	}
	return a.saveAndView(ctx, stored)
}

// CreateDraft creates a new draft version from the current published version.
func (a *Author) CreateDraft(ctx context.Context, in inbound.CreateLessonDraftInput) (inbound.LessonDetailView, error) {
	stored, err := a.loadOwnedLesson(ctx, in.Actor, in.LessonID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := checkExpectedVersion(stored, in.ExpectedVersion); err != nil {
		return inbound.LessonDetailView{}, err
	}
	if _, err := stored.Lesson.CreateDraftFromPublishedVersion(changeTime(a.clock)); err != nil {
		return inbound.LessonDetailView{}, err
	}
	return a.saveAndView(ctx, stored)
}

// loadForVersionOp loads an owned lesson and validates the expected aggregate
// version and the target content version number.
func (a *Author) loadForVersionOp(ctx context.Context, actor inbound.Identity, rawLessonID string, target int, expected int64) (outbound.StoredLesson, domainlesson.VersionNumber, error) {
	stored, err := a.loadOwnedLesson(ctx, actor, rawLessonID)
	if err != nil {
		return outbound.StoredLesson{}, 0, err
	}
	if err := checkExpectedVersion(stored, expected); err != nil {
		return outbound.StoredLesson{}, 0, err
	}
	number, err := targetVersion(target)
	if err != nil {
		return outbound.StoredLesson{}, 0, err
	}
	return stored, number, nil
}
