package lesson

import (
	"context"

	domainlesson "github.com/seplatform/backend/internal/domain/lesson"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

// UpdateDraftContent changes the title and introduction of one draft version.
func (a *Author) UpdateDraftContent(ctx context.Context, in inbound.UpdateLessonDraftContentInput) (inbound.LessonDetailView, error) {
	stored, err := a.loadOwnedLesson(ctx, in.Actor, in.LessonID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := checkExpectedVersion(stored, in.ExpectedVersion); err != nil {
		return inbound.LessonDetailView{}, err
	}
	number, err := targetVersion(in.TargetVersion)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	version, err := stored.Lesson.Version(number)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}

	title := version.Title()
	if in.Title != nil {
		title, err = domainlesson.NewVersionTitle(*in.Title)
		if err != nil {
			return inbound.LessonDetailView{}, err
		}
	}
	introduction := version.Introduction()
	if in.Introduction != nil {
		introduction, err = domainlesson.NewIntroduction(*in.Introduction)
		if err != nil {
			return inbound.LessonDetailView{}, err
		}
	}

	if err := stored.Lesson.UpdateDraftContent(number, title, introduction, changeTime(a.clock)); err != nil {
		return inbound.LessonDetailView{}, err
	}
	return a.saveAndView(ctx, stored)
}

// AddObjective adds one learning objective to a draft version.
func (a *Author) AddObjective(ctx context.Context, in inbound.AddLessonObjectiveInput) (inbound.LessonDetailView, error) {
	stored, err := a.loadOwnedLesson(ctx, in.Actor, in.LessonID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := checkExpectedVersion(stored, in.ExpectedVersion); err != nil {
		return inbound.LessonDetailView{}, err
	}
	number, err := targetVersion(in.TargetVersion)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	rawID, err := a.ids.NewID(ctx)
	if err != nil {
		return inbound.LessonDetailView{}, customerrors.Wrap(err, customerrors.KindInternal, "lesson_id_generation_failed", "lesson id could not be made")
	}
	id, err := domainlesson.NewObjectiveID(rawID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	description, err := domainlesson.NewObjectiveDescription(in.Description)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	objective, err := domainlesson.NewLearningObjective(id, description, domainlesson.CognitiveLevel(in.Level))
	if err != nil {
		return inbound.LessonDetailView{}, err
	}

	if err := stored.Lesson.AddLearningObjective(number, objective, changeTime(a.clock)); err != nil {
		return inbound.LessonDetailView{}, err
	}
	return a.saveAndView(ctx, stored)
}

// UpdateObjective changes one learning objective of a draft version.
func (a *Author) UpdateObjective(ctx context.Context, in inbound.UpdateLessonObjectiveInput) (inbound.LessonDetailView, error) {
	stored, err := a.loadOwnedLesson(ctx, in.Actor, in.LessonID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := checkExpectedVersion(stored, in.ExpectedVersion); err != nil {
		return inbound.LessonDetailView{}, err
	}
	number, err := targetVersion(in.TargetVersion)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	id, err := domainlesson.NewObjectiveID(in.ObjectiveID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	description, err := domainlesson.NewObjectiveDescription(in.Description)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	objective, err := domainlesson.NewLearningObjective(id, description, domainlesson.CognitiveLevel(in.Level))
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := stored.Lesson.UpdateLearningObjective(number, objective, changeTime(a.clock)); err != nil {
		return inbound.LessonDetailView{}, err
	}
	return a.saveAndView(ctx, stored)
}

// RemoveObjective removes one learning objective of a draft version.
func (a *Author) RemoveObjective(ctx context.Context, in inbound.RemoveLessonObjectiveInput) (inbound.LessonDetailView, error) {
	stored, err := a.loadOwnedLesson(ctx, in.Actor, in.LessonID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := checkExpectedVersion(stored, in.ExpectedVersion); err != nil {
		return inbound.LessonDetailView{}, err
	}
	number, err := targetVersion(in.TargetVersion)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	id, err := domainlesson.NewObjectiveID(in.ObjectiveID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := stored.Lesson.RemoveLearningObjective(number, id, changeTime(a.clock)); err != nil {
		return inbound.LessonDetailView{}, err
	}
	return a.saveAndView(ctx, stored)
}

// AddSection appends one section to a draft version.
func (a *Author) AddSection(ctx context.Context, in inbound.AddLessonSectionInput) (inbound.LessonDetailView, error) {
	stored, err := a.loadOwnedLesson(ctx, in.Actor, in.LessonID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := checkExpectedVersion(stored, in.ExpectedVersion); err != nil {
		return inbound.LessonDetailView{}, err
	}
	number, err := targetVersion(in.TargetVersion)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	title, err := domainlesson.NewSectionTitle(in.Title)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	rawID, err := a.ids.NewID(ctx)
	if err != nil {
		return inbound.LessonDetailView{}, customerrors.Wrap(err, customerrors.KindInternal, "lesson_id_generation_failed", "lesson id could not be made")
	}
	id, err := domainlesson.NewSectionID(rawID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if _, err := stored.Lesson.AddSection(number, id, title, changeTime(a.clock)); err != nil {
		return inbound.LessonDetailView{}, err
	}
	return a.saveAndView(ctx, stored)
}

// RenameSection changes one section title of a draft version.
func (a *Author) RenameSection(ctx context.Context, in inbound.RenameLessonSectionInput) (inbound.LessonDetailView, error) {
	stored, err := a.loadOwnedLesson(ctx, in.Actor, in.LessonID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := checkExpectedVersion(stored, in.ExpectedVersion); err != nil {
		return inbound.LessonDetailView{}, err
	}
	number, err := targetVersion(in.TargetVersion)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	id, err := domainlesson.NewSectionID(in.SectionID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	title, err := domainlesson.NewSectionTitle(in.Title)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := stored.Lesson.RenameSection(number, id, title, changeTime(a.clock)); err != nil {
		return inbound.LessonDetailView{}, err
	}
	return a.saveAndView(ctx, stored)
}

// MoveSection moves one section of a draft version to a new 1-based position.
func (a *Author) MoveSection(ctx context.Context, in inbound.MoveLessonSectionInput) (inbound.LessonDetailView, error) {
	stored, err := a.loadOwnedLesson(ctx, in.Actor, in.LessonID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := checkExpectedVersion(stored, in.ExpectedVersion); err != nil {
		return inbound.LessonDetailView{}, err
	}
	number, err := targetVersion(in.TargetVersion)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	id, err := domainlesson.NewSectionID(in.SectionID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	position, err := domainlesson.NewSectionPosition(in.Position)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := stored.Lesson.MoveSection(number, id, position, changeTime(a.clock)); err != nil {
		return inbound.LessonDetailView{}, err
	}
	return a.saveAndView(ctx, stored)
}

// RemoveSection removes one section of a draft version.
func (a *Author) RemoveSection(ctx context.Context, in inbound.RemoveLessonSectionInput) (inbound.LessonDetailView, error) {
	stored, err := a.loadOwnedLesson(ctx, in.Actor, in.LessonID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := checkExpectedVersion(stored, in.ExpectedVersion); err != nil {
		return inbound.LessonDetailView{}, err
	}
	number, err := targetVersion(in.TargetVersion)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	id, err := domainlesson.NewSectionID(in.SectionID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := stored.Lesson.RemoveSection(number, id, changeTime(a.clock)); err != nil {
		return inbound.LessonDetailView{}, err
	}
	return a.saveAndView(ctx, stored)
}

func blockMetadata(in inbound.LessonBlockMetadataInput) domainlesson.BlockMetadata {
	return domainlesson.NewBlockMetadata(in.Language, in.Caption, in.AltText, in.Format)
}

// AddBlock appends one content block to a section of a draft version.
func (a *Author) AddBlock(ctx context.Context, in inbound.AddLessonBlockInput) (inbound.LessonDetailView, error) {
	stored, err := a.loadOwnedLesson(ctx, in.Actor, in.LessonID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := checkExpectedVersion(stored, in.ExpectedVersion); err != nil {
		return inbound.LessonDetailView{}, err
	}
	number, err := targetVersion(in.TargetVersion)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	sectionID, err := domainlesson.NewSectionID(in.SectionID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	rawID, err := a.ids.NewID(ctx)
	if err != nil {
		return inbound.LessonDetailView{}, customerrors.Wrap(err, customerrors.KindInternal, "lesson_id_generation_failed", "lesson id could not be made")
	}
	blockID, err := domainlesson.NewBlockID(rawID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	content, err := domainlesson.NewBlockContent(in.Content)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if _, err := stored.Lesson.AddContentBlock(number, sectionID, blockID, domainlesson.BlockType(in.BlockType), content, blockMetadata(in.Metadata), changeTime(a.clock)); err != nil {
		return inbound.LessonDetailView{}, err
	}
	return a.saveAndView(ctx, stored)
}

// UpdateBlock changes one content block of a draft version.
func (a *Author) UpdateBlock(ctx context.Context, in inbound.UpdateLessonBlockInput) (inbound.LessonDetailView, error) {
	stored, err := a.loadOwnedLesson(ctx, in.Actor, in.LessonID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := checkExpectedVersion(stored, in.ExpectedVersion); err != nil {
		return inbound.LessonDetailView{}, err
	}
	number, err := targetVersion(in.TargetVersion)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	sectionID, err := domainlesson.NewSectionID(in.SectionID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	blockID, err := domainlesson.NewBlockID(in.BlockID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	content, err := domainlesson.NewBlockContent(in.Content)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := stored.Lesson.UpdateContentBlock(number, sectionID, blockID, domainlesson.BlockType(in.BlockType), content, blockMetadata(in.Metadata), changeTime(a.clock)); err != nil {
		return inbound.LessonDetailView{}, err
	}
	return a.saveAndView(ctx, stored)
}

// MoveBlock moves one block within its section to a new 1-based position.
func (a *Author) MoveBlock(ctx context.Context, in inbound.MoveLessonBlockInput) (inbound.LessonDetailView, error) {
	stored, err := a.loadOwnedLesson(ctx, in.Actor, in.LessonID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := checkExpectedVersion(stored, in.ExpectedVersion); err != nil {
		return inbound.LessonDetailView{}, err
	}
	number, err := targetVersion(in.TargetVersion)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	sectionID, err := domainlesson.NewSectionID(in.SectionID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	blockID, err := domainlesson.NewBlockID(in.BlockID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	position, err := domainlesson.NewBlockPosition(in.Position)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := stored.Lesson.MoveContentBlock(number, sectionID, blockID, position, changeTime(a.clock)); err != nil {
		return inbound.LessonDetailView{}, err
	}
	return a.saveAndView(ctx, stored)
}

// RemoveBlock removes one content block of a draft version.
func (a *Author) RemoveBlock(ctx context.Context, in inbound.RemoveLessonBlockInput) (inbound.LessonDetailView, error) {
	stored, err := a.loadOwnedLesson(ctx, in.Actor, in.LessonID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := checkExpectedVersion(stored, in.ExpectedVersion); err != nil {
		return inbound.LessonDetailView{}, err
	}
	number, err := targetVersion(in.TargetVersion)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	sectionID, err := domainlesson.NewSectionID(in.SectionID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	blockID, err := domainlesson.NewBlockID(in.BlockID)
	if err != nil {
		return inbound.LessonDetailView{}, err
	}
	if err := stored.Lesson.RemoveContentBlock(number, sectionID, blockID, changeTime(a.clock)); err != nil {
		return inbound.LessonDetailView{}, err
	}
	return a.saveAndView(ctx, stored)
}

// saveAndView saves the changed lesson and returns the detail view with the
// new aggregate version.
func (a *Author) saveAndView(ctx context.Context, stored outbound.StoredLesson) (inbound.LessonDetailView, error) {
	if err := a.save(ctx, stored); err != nil {
		return inbound.LessonDetailView{}, err
	}
	stored.Version++
	return detailView(stored), nil
}
