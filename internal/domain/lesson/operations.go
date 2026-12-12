package lesson

import (
	"time"

	"github.com/seplatform/backend/internal/shared/customerrors"
)

// UpdateDraftContent updates the title and introduction of a draft version.
func (l *Lesson) UpdateDraftContent(number VersionNumber, title VersionTitle, introduction Introduction, now time.Time) error {
	if err := l.validateChangeTime(now); err != nil {
		return err
	}
	v, idx, err := l.versionByNumber(number)
	if err != nil {
		return err
	}
	if err := v.ensureDraftMutable(); err != nil {
		return err
	}
	if title.IsZero() {
		return customerrors.Invalid("lesson_version_title_invalid", "lesson version title must be set")
	}
	next, err := v.touch(now)
	if err != nil {
		return err
	}
	next.title = title
	next.introduction = introduction
	l.versions[idx] = next
	l.updatedAt = now.UTC()
	return nil
}

// AddLearningObjective adds a learning objective to a draft version.
func (l *Lesson) AddLearningObjective(number VersionNumber, objective LearningObjective, now time.Time) error {
	if err := l.validateChangeTime(now); err != nil {
		return err
	}
	v, idx, err := l.versionByNumber(number)
	if err != nil {
		return err
	}
	if err := v.ensureDraftMutable(); err != nil {
		return err
	}
	if objective.ID().IsZero() {
		return customerrors.Invalid("lesson_objective_id_invalid", "learning objective id must be set")
	}
	for _, o := range v.objectives {
		if o.ID().Equals(objective.ID()) {
			return customerrors.Conflict("lesson_objective_already_exists", "this learning objective id is already used in the version")
		}
	}
	next, err := v.touch(now)
	if err != nil {
		return err
	}
	next.objectives = append(next.objectives, objective)
	l.versions[idx] = next
	l.updatedAt = now.UTC()
	return nil
}

// UpdateLearningObjective updates a learning objective in a draft version.
func (l *Lesson) UpdateLearningObjective(number VersionNumber, objective LearningObjective, now time.Time) error {
	if err := l.validateChangeTime(now); err != nil {
		return err
	}
	v, idx, err := l.versionByNumber(number)
	if err != nil {
		return err
	}
	if err := v.ensureDraftMutable(); err != nil {
		return err
	}
	pos := -1
	for i, o := range v.objectives {
		if o.ID().Equals(objective.ID()) {
			pos = i
			break
		}
	}
	if pos < 0 {
		return customerrors.NotFound("lesson_objective_not_found", "learning objective was not found in this version")
	}
	next, err := v.touch(now)
	if err != nil {
		return err
	}
	next.objectives[pos] = objective
	l.versions[idx] = next
	l.updatedAt = now.UTC()
	return nil
}

// RemoveLearningObjective removes a learning objective from a draft version.
func (l *Lesson) RemoveLearningObjective(number VersionNumber, id ObjectiveID, now time.Time) error {
	if err := l.validateChangeTime(now); err != nil {
		return err
	}
	v, idx, err := l.versionByNumber(number)
	if err != nil {
		return err
	}
	if err := v.ensureDraftMutable(); err != nil {
		return err
	}
	pos := -1
	for i, o := range v.objectives {
		if o.ID().Equals(id) {
			pos = i
			break
		}
	}
	if pos < 0 {
		return customerrors.NotFound("lesson_objective_not_found", "learning objective was not found in this version")
	}
	next, err := v.touch(now)
	if err != nil {
		return err
	}
	next.objectives = append(next.objectives[:pos], next.objectives[pos+1:]...)
	l.versions[idx] = next
	l.updatedAt = now.UTC()
	return nil
}

// AddSection appends a section to a draft version.
func (l *Lesson) AddSection(number VersionNumber, id SectionID, title SectionTitle, now time.Time) (Section, error) {
	if err := l.validateChangeTime(now); err != nil {
		return Section{}, err
	}
	v, idx, err := l.versionByNumber(number)
	if err != nil {
		return Section{}, err
	}
	if err := v.ensureDraftMutable(); err != nil {
		return Section{}, err
	}
	for _, s := range v.sections {
		if s.ID().Equals(id) {
			return Section{}, customerrors.Conflict("lesson_section_already_exists", "this section id is already used in the version")
		}
	}
	pos, err := NewSectionPosition(len(v.sections) + 1)
	if err != nil {
		return Section{}, err
	}
	section, err := NewSection(id, title, pos)
	if err != nil {
		return Section{}, err
	}
	next, err := v.touch(now)
	if err != nil {
		return Section{}, err
	}
	next.sections = append(next.sections, section)
	l.versions[idx] = next
	l.updatedAt = now.UTC()
	return section, nil
}

// RenameSection renames a section in a draft version.
func (l *Lesson) RenameSection(number VersionNumber, id SectionID, title SectionTitle, now time.Time) error {
	if err := l.validateChangeTime(now); err != nil {
		return err
	}
	v, idx, err := l.versionByNumber(number)
	if err != nil {
		return err
	}
	if err := v.ensureDraftMutable(); err != nil {
		return err
	}
	secIdx := indexOfSection(v.sections, id)
	if secIdx < 0 {
		return notFoundSection(id)
	}
	updated, err := v.sections[secIdx].withTitle(title)
	if err != nil {
		return err
	}
	next, err := v.touch(now)
	if err != nil {
		return err
	}
	next.sections[secIdx] = updated
	l.versions[idx] = next
	l.updatedAt = now.UTC()
	return nil
}

// MoveSection moves a section to a new position in a draft version.
func (l *Lesson) MoveSection(number VersionNumber, id SectionID, to SectionPosition, now time.Time) error {
	if err := l.validateChangeTime(now); err != nil {
		return err
	}
	v, idx, err := l.versionByNumber(number)
	if err != nil {
		return err
	}
	if err := v.ensureDraftMutable(); err != nil {
		return err
	}
	from := indexOfSection(v.sections, id)
	if from < 0 {
		return notFoundSection(id)
	}
	toIdx := to.Int()
	if toIdx < 1 || toIdx > len(v.sections) {
		return customerrors.Invalid("lesson_section_position_invalid", "section position is outside the section list")
	}
	next, err := v.touch(now)
	if err != nil {
		return err
	}
	if from == toIdx-1 {
		l.versions[idx] = next
		l.updatedAt = now.UTC()
		return nil
	}
	reordered := make([]Section, 0, len(v.sections))
	for i, s := range v.sections {
		if i == from {
			continue
		}
		reordered = append(reordered, s)
	}
	reordered = append(reordered, Section{})
	copy(reordered[toIdx:], reordered[toIdx-1:])
	reordered[toIdx-1] = v.sections[from]
	renumbered, err := renumberSections(reordered)
	if err != nil {
		return err
	}
	next.sections = renumbered
	l.versions[idx] = next
	l.updatedAt = now.UTC()
	return nil
}

// RemoveSection removes a section from a draft version and closes the gap.
func (l *Lesson) RemoveSection(number VersionNumber, id SectionID, now time.Time) error {
	if err := l.validateChangeTime(now); err != nil {
		return err
	}
	v, idx, err := l.versionByNumber(number)
	if err != nil {
		return err
	}
	if err := v.ensureDraftMutable(); err != nil {
		return err
	}
	secIdx := indexOfSection(v.sections, id)
	if secIdx < 0 {
		return notFoundSection(id)
	}
	next, err := v.touch(now)
	if err != nil {
		return err
	}
	remaining := make([]Section, 0, len(v.sections)-1)
	remaining = append(remaining, v.sections[:secIdx]...)
	remaining = append(remaining, v.sections[secIdx+1:]...)
	renumbered, err := renumberSections(remaining)
	if err != nil {
		return err
	}
	next.sections = renumbered
	l.versions[idx] = next
	l.updatedAt = now.UTC()
	return nil
}

// AddContentBlock appends a content block to a section in a draft version.
func (l *Lesson) AddContentBlock(number VersionNumber, sectionID SectionID, blockID BlockID, kind BlockType, content BlockContent, metadata BlockMetadata, now time.Time) (ContentBlock, error) {
	if err := l.validateChangeTime(now); err != nil {
		return ContentBlock{}, err
	}
	v, idx, err := l.versionByNumber(number)
	if err != nil {
		return ContentBlock{}, err
	}
	if err := v.ensureDraftMutable(); err != nil {
		return ContentBlock{}, err
	}
	secIdx := indexOfSection(v.sections, sectionID)
	if secIdx < 0 {
		return ContentBlock{}, notFoundSection(sectionID)
	}
	// ensure unique within version (across all sections)
	if l.blockExistsInVersion(v, blockID) {
		return ContentBlock{}, customerrors.Conflict("lesson_block_already_exists", "this content block id is already used in the version")
	}
	pos, err := NewBlockPosition(len(v.sections[secIdx].Blocks()) + 1)
	if err != nil {
		return ContentBlock{}, err
	}
	block, err := NewContentBlock(blockID, kind, content, metadata, pos)
	if err != nil {
		return ContentBlock{}, err
	}
	updatedSection, err := v.sections[secIdx].addBlock(block)
	if err != nil {
		return ContentBlock{}, err
	}
	next, err := v.touch(now)
	if err != nil {
		return ContentBlock{}, err
	}
	next.sections[secIdx] = updatedSection
	l.versions[idx] = next
	l.updatedAt = now.UTC()
	// return block with assigned position
	blocks := updatedSection.Blocks()
	return blocks[len(blocks)-1], nil
}

// UpdateContentBlock updates a content block in a draft version.
func (l *Lesson) UpdateContentBlock(number VersionNumber, sectionID SectionID, blockID BlockID, kind BlockType, content BlockContent, metadata BlockMetadata, now time.Time) error {
	if err := l.validateChangeTime(now); err != nil {
		return err
	}
	v, idx, err := l.versionByNumber(number)
	if err != nil {
		return err
	}
	if err := v.ensureDraftMutable(); err != nil {
		return err
	}
	secIdx := indexOfSection(v.sections, sectionID)
	if secIdx < 0 {
		return notFoundSection(sectionID)
	}
	existing, found := findBlock(v.sections[secIdx], blockID)
	if !found {
		return notFoundBlock(blockID)
	}
	updated, err := NewContentBlock(blockID, kind, content, metadata, existing.Position())
	if err != nil {
		return err
	}
	updatedSection, err := v.sections[secIdx].updateBlock(updated)
	if err != nil {
		return err
	}
	next, err := v.touch(now)
	if err != nil {
		return err
	}
	next.sections[secIdx] = updatedSection
	l.versions[idx] = next
	l.updatedAt = now.UTC()
	return nil
}

// MoveContentBlock moves a content block within a section in a draft version.
func (l *Lesson) MoveContentBlock(number VersionNumber, sectionID SectionID, blockID BlockID, to BlockPosition, now time.Time) error {
	if err := l.validateChangeTime(now); err != nil {
		return err
	}
	v, idx, err := l.versionByNumber(number)
	if err != nil {
		return err
	}
	if err := v.ensureDraftMutable(); err != nil {
		return err
	}
	secIdx := indexOfSection(v.sections, sectionID)
	if secIdx < 0 {
		return notFoundSection(sectionID)
	}
	updatedSection, err := v.sections[secIdx].moveBlock(blockID, to.Int())
	if err != nil {
		return err
	}
	next, err := v.touch(now)
	if err != nil {
		return err
	}
	next.sections[secIdx] = updatedSection
	l.versions[idx] = next
	l.updatedAt = now.UTC()
	return nil
}

// RemoveContentBlock removes a content block from a section in a draft version.
func (l *Lesson) RemoveContentBlock(number VersionNumber, sectionID SectionID, blockID BlockID, now time.Time) error {
	if err := l.validateChangeTime(now); err != nil {
		return err
	}
	v, idx, err := l.versionByNumber(number)
	if err != nil {
		return err
	}
	if err := v.ensureDraftMutable(); err != nil {
		return err
	}
	secIdx := indexOfSection(v.sections, sectionID)
	if secIdx < 0 {
		return notFoundSection(sectionID)
	}
	updatedSection, err := v.sections[secIdx].removeBlock(blockID)
	if err != nil {
		return err
	}
	next, err := v.touch(now)
	if err != nil {
		return err
	}
	next.sections[secIdx] = updatedSection
	l.versions[idx] = next
	l.updatedAt = now.UTC()
	return nil
}

func (l *Lesson) blockExistsInVersion(v LessonVersion, id BlockID) bool {
	for _, s := range v.sections {
		for _, b := range s.Blocks() {
			if b.ID().Equals(id) {
				return true
			}
		}
	}
	return false
}

func findBlock(s Section, id BlockID) (ContentBlock, bool) {
	for _, b := range s.Blocks() {
		if b.ID().Equals(id) {
			return b, true
		}
	}
	return ContentBlock{}, false
}

func indexOfSection(sections []Section, id SectionID) int {
	for i, s := range sections {
		if s.ID().Equals(id) {
			return i
		}
	}
	return -1
}

func notFoundSection(id SectionID) error {
	return customerrors.NotFound("lesson_section_not_found", "section "+id.String()+" is not part of this version")
}

func renumberSections(sections []Section) ([]Section, error) {
	out := make([]Section, len(sections))
	for i, s := range sections {
		pos, err := NewSectionPosition(i + 1)
		if err != nil {
			return nil, err
		}
		ns, err := s.withPosition(pos)
		if err != nil {
			return nil, err
		}
		out[i] = ns
	}
	return out, nil
}

// SubmitForReview submits a draft version for review.
// Publication-readiness validation is applied here.
func (l *Lesson) SubmitForReview(number VersionNumber, now time.Time) error {
	if err := l.validateChangeTime(now); err != nil {
		return err
	}
	v, idx, err := l.versionByNumber(number)
	if err != nil {
		return err
	}
	if v.status != VersionDraft {
		return customerrors.Conflict("lesson_version_invalid_transition", "only a draft lesson version can be submitted for review")
	}
	if err := validateVersionReadyForReview(v.title, v.introduction, v.objectives, v.sections); err != nil {
		return err
	}
	next, err := v.touch(now)
	if err != nil {
		return err
	}
	next.status = VersionInReview
	next.rejectionReason = RejectionReason{}
	l.versions[idx] = next
	l.updatedAt = now.UTC()
	return nil
}

// ApproveVersion approves a version that is in review.
func (l *Lesson) ApproveVersion(number VersionNumber, now time.Time) error {
	if err := l.validateChangeTime(now); err != nil {
		return err
	}
	v, idx, err := l.versionByNumber(number)
	if err != nil {
		return err
	}
	if v.status != VersionInReview {
		return customerrors.Conflict("lesson_version_invalid_transition", "only a lesson version in review can be approved")
	}
	next, err := v.touch(now)
	if err != nil {
		return err
	}
	next.status = VersionApproved
	l.versions[idx] = next
	l.updatedAt = now.UTC()
	return nil
}

// RejectVersion rejects a version that is in review with a reason.
func (l *Lesson) RejectVersion(number VersionNumber, reason RejectionReason, now time.Time) error {
	if err := l.validateChangeTime(now); err != nil {
		return err
	}
	if reason.IsZero() {
		return customerrors.Invalid("lesson_rejection_reason_invalid", "rejection reason must be set")
	}
	v, idx, err := l.versionByNumber(number)
	if err != nil {
		return err
	}
	if v.status != VersionInReview {
		return customerrors.Conflict("lesson_version_invalid_transition", "only a lesson version in review can be rejected")
	}
	next, err := v.touch(now)
	if err != nil {
		return err
	}
	next.status = VersionRejected
	next.rejectionReason = reason
	l.versions[idx] = next
	l.updatedAt = now.UTC()
	return nil
}

// ReturnRejectedVersionToDraft returns a rejected version to draft for editing.
func (l *Lesson) ReturnRejectedVersionToDraft(number VersionNumber, now time.Time) error {
	if err := l.validateChangeTime(now); err != nil {
		return err
	}
	v, idx, err := l.versionByNumber(number)
	if err != nil {
		return err
	}
	if v.status != VersionRejected {
		return customerrors.Conflict("lesson_version_invalid_transition", "only a rejected lesson version can be returned to draft")
	}
	next, err := v.touch(now)
	if err != nil {
		return err
	}
	next.status = VersionDraft
	next.rejectionReason = RejectionReason{}
	l.versions[idx] = next
	l.updatedAt = now.UTC()
	return nil
}

// PublishApprovedVersion publishes an approved version.
// It preserves previous published versions as history and makes this version current.
func (l *Lesson) PublishApprovedVersion(number VersionNumber, now time.Time) error {
	if err := l.validateChangeTime(now); err != nil {
		return err
	}
	v, idx, err := l.versionByNumber(number)
	if err != nil {
		return err
	}
	if v.status != VersionApproved {
		return customerrors.Conflict("lesson_version_invalid_transition", "only an approved lesson version can be published")
	}
	// defensive readiness check
	if err := validateVersionReadyForReview(v.title, v.introduction, v.objectives, v.sections); err != nil {
		return err
	}
	next, err := v.touch(now)
	if err != nil {
		return err
	}
	next.status = VersionPublished
	next.rejectionReason = RejectionReason{}
	l.versions[idx] = next
	l.publishedVersion = next.number
	l.hasPublished = true
	l.updatedAt = now.UTC()
	return nil
}

// CreateDraftFromPublishedVersion creates a new draft version based on the current published version.
// The new version becomes the only active candidate.
func (l *Lesson) CreateDraftFromPublishedVersion(now time.Time) (LessonVersion, error) {
	if err := l.validateChangeTime(now); err != nil {
		return LessonVersion{}, err
	}
	if _, exists := l.activeCandidateIndex(); exists {
		return LessonVersion{}, customerrors.Conflict("lesson_version_candidate_exists", "a lesson can have only one active candidate version")
	}
	current, ok := l.CurrentPublishedVersion()
	if !ok {
		return LessonVersion{}, customerrors.Conflict("lesson_version_not_published", "a new draft can only be created from the current published version")
	}
	nextNumber, err := NewVersionNumber(len(l.versions) + 1)
	if err != nil {
		return LessonVersion{}, err
	}
	// clone content from published version
	cloned := LessonVersion{
		number:       nextNumber,
		title:        current.title,
		introduction: current.introduction,
		objectives:   current.Objectives(),
		sections:     cloneSections(current.sections),
		status:       VersionDraft,
		createdAt:    now.UTC(),
		updatedAt:    now.UTC(),
	}
	// cloned is a draft; no rejection reason
	l.versions = append(l.versions, cloned)
	l.updatedAt = now.UTC()
	return cloned, nil
}

func cloneSections(sections []Section) []Section {
	out := make([]Section, len(sections))
	for i, s := range sections {
		out[i] = Section{
			id:       s.id,
			title:    s.title,
			position: s.position,
			blocks:   s.Blocks(),
		}
	}
	return out
}
