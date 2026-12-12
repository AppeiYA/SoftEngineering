package lesson

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/seplatform/backend/internal/shared/customerrors"
)

// VersionNumber is the sequential number of a lesson version. It starts at 1.
type VersionNumber int

// NewVersionNumber builds a version number.
func NewVersionNumber(n int) (VersionNumber, error) {
	if n < 1 {
		return 0, customerrors.Invalid("lesson_version_number_invalid", "lesson version number must be 1 or more")
	}
	return VersionNumber(n), nil
}

// Int returns the number as a plain int.
func (n VersionNumber) Int() int { return int(n) }

// VersionStatus is the lifecycle state of a lesson version.
type VersionStatus string

const (
	VersionDraft     VersionStatus = "draft"
	VersionInReview  VersionStatus = "in_review"
	VersionApproved  VersionStatus = "approved"
	VersionRejected  VersionStatus = "rejected"
	VersionPublished VersionStatus = "published"
)

// IsValid reports whether the status is known.
func (s VersionStatus) IsValid() bool {
	switch s {
	case VersionDraft, VersionInReview, VersionApproved, VersionRejected, VersionPublished:
		return true
	default:
		return false
	}
}

// VersionTitle is the title of a lesson version.
type VersionTitle struct {
	value string
}

// NewVersionTitle builds a version title.
func NewVersionTitle(raw string) (VersionTitle, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxTitleRunes {
		return VersionTitle{}, customerrors.Invalid("lesson_version_title_invalid", "lesson version title must be 1 to 200 characters")
	}
	return VersionTitle{value: value}, nil
}

// String returns the raw value.
func (t VersionTitle) String() string { return t.value }

// IsZero reports whether the title is not set.
func (t VersionTitle) IsZero() bool { return t.value == "" }

// Introduction is the opening text of a lesson version.
type Introduction struct {
	value string
}

// NewIntroduction builds an introduction. It may be empty for drafts.
func NewIntroduction(raw string) (Introduction, error) {
	value := strings.TrimSpace(raw)
	if utf8.RuneCountInString(value) > maxContentRunes {
		return Introduction{}, customerrors.Invalid("lesson_version_introduction_invalid", "lesson introduction must be at most 20000 characters")
	}
	return Introduction{value: value}, nil
}

// String returns the raw value.
func (i Introduction) String() string { return i.value }

// IsEmpty reports whether the introduction has no text.
func (i Introduction) IsEmpty() bool { return strings.TrimSpace(i.value) == "" }

// RejectionReason explains why a version was rejected.
type RejectionReason struct {
	value string
}

// NewRejectionReason builds a rejection reason.
func NewRejectionReason(raw string) (RejectionReason, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxReasonRunes {
		return RejectionReason{}, customerrors.Invalid("lesson_rejection_reason_invalid", "rejection reason must be 1 to 1000 characters")
	}
	return RejectionReason{value: value}, nil
}

// String returns the raw value.
func (r RejectionReason) String() string { return r.value }

// IsZero reports whether the reason is not set.
func (r RejectionReason) IsZero() bool { return r.value == "" }

// LessonVersion is one version of a lesson's educational content.
type LessonVersion struct {
	number          VersionNumber
	title           VersionTitle
	introduction    Introduction
	objectives      []LearningObjective
	sections        []Section
	status          VersionStatus
	rejectionReason RejectionReason
	createdAt       time.Time
	updatedAt       time.Time
}

// NewLessonVersion builds a draft lesson version. Drafts may be incomplete.
func NewLessonVersion(number VersionNumber, title VersionTitle, introduction Introduction, now time.Time) (LessonVersion, error) {
	if _, err := NewVersionNumber(number.Int()); err != nil {
		return LessonVersion{}, err
	}
	if title.IsZero() {
		return LessonVersion{}, customerrors.Invalid("lesson_version_title_invalid", "lesson version title must be set")
	}
	if now.IsZero() {
		return LessonVersion{}, customerrors.Invalid("lesson_version_timestamp_invalid", "lesson version create time must be set")
	}
	return LessonVersion{
		number:       number,
		title:        title,
		introduction: introduction,
		objectives:   []LearningObjective{},
		sections:     []Section{},
		status:       VersionDraft,
		createdAt:    now.UTC(),
		updatedAt:    now.UTC(),
	}, nil
}

// RestoreLessonVersion rebuilds a lesson version from stored data.
func RestoreLessonVersion(
	number VersionNumber,
	title VersionTitle,
	introduction Introduction,
	objectives []LearningObjective,
	sections []Section,
	status VersionStatus,
	rejectionReason RejectionReason,
	createdAt, updatedAt time.Time,
) (LessonVersion, error) {
	if _, err := NewVersionNumber(number.Int()); err != nil {
		return LessonVersion{}, customerrors.Internal("lesson_version_invalid_state", "stored lesson version number must be 1 or more")
	}
	if title.IsZero() {
		return LessonVersion{}, customerrors.Internal("lesson_version_invalid_state", "stored lesson version title must be set")
	}
	if !status.IsValid() {
		return LessonVersion{}, customerrors.Internal("lesson_version_invalid_state", "stored lesson version status is not known")
	}
	if err := validateTimes(createdAt, updatedAt); err != nil {
		return LessonVersion{}, err
	}

	obj := make([]LearningObjective, len(objectives))
	copy(obj, objectives)
	seenObj := make(map[string]struct{}, len(obj))
	for _, o := range obj {
		if o.ID().IsZero() {
			return LessonVersion{}, customerrors.Internal("lesson_objective_invalid_state", "stored lesson version has an objective without an id")
		}
		key := o.ID().String()
		if _, exists := seenObj[key]; exists {
			return LessonVersion{}, customerrors.Internal("lesson_objective_duplicate", "stored lesson version has a duplicate learning objective id")
		}
		seenObj[key] = struct{}{}
	}

	secs := make([]Section, len(sections))
	copy(secs, sections)
	seenSec := make(map[string]struct{}, len(secs))
	seenBlock := make(map[string]struct{})
	for i, s := range secs {
		if s.ID().IsZero() {
			return LessonVersion{}, customerrors.Internal("lesson_section_invalid_state", "stored lesson version has a section without an id")
		}
		key := s.ID().String()
		if _, exists := seenSec[key]; exists {
			return LessonVersion{}, customerrors.Internal("lesson_section_duplicate", "stored lesson version has a duplicate section id")
		}
		seenSec[key] = struct{}{}
		if s.Position().Int() != i+1 {
			return LessonVersion{}, customerrors.Internal("lesson_section_position_invalid", "stored lesson sections must have contiguous positions from 1")
		}
		for _, b := range s.Blocks() {
			bk := b.ID().String()
			if _, exists := seenBlock[bk]; exists {
				return LessonVersion{}, customerrors.Internal("lesson_block_duplicate", "stored lesson version has a duplicate content block id")
			}
			seenBlock[bk] = struct{}{}
		}
	}

	// Rejection reason rules.
	if status == VersionRejected {
		if rejectionReason.IsZero() {
			return LessonVersion{}, customerrors.Internal("lesson_version_invalid_state", "stored rejected lesson version must have a rejection reason")
		}
	} else {
		if !rejectionReason.IsZero() {
			return LessonVersion{}, customerrors.Internal("lesson_version_invalid_state", "only rejected lesson versions may have a rejection reason")
		}
	}

	// Published versions must satisfy submission-readiness invariants.
	if status == VersionPublished {
		if err := validateVersionReadyForReview(title, introduction, obj, secs); err != nil {
			// convert invalid to internal for stored state
			return LessonVersion{}, customerrors.Internal("lesson_version_invalid_state", "stored published lesson version is not valid: "+err.Error())
		}
	}

	return LessonVersion{
		number:          number,
		title:           title,
		introduction:    introduction,
		objectives:      obj,
		sections:        secs,
		status:          status,
		rejectionReason: rejectionReason,
		createdAt:       createdAt.UTC(),
		updatedAt:       updatedAt.UTC(),
	}, nil
}

// Number returns the version number.
func (v LessonVersion) Number() VersionNumber { return v.number }

// Title returns the version title.
func (v LessonVersion) Title() VersionTitle { return v.title }

// Introduction returns the introduction.
func (v LessonVersion) Introduction() Introduction { return v.introduction }

// Objectives returns a copy of learning objectives.
func (v LessonVersion) Objectives() []LearningObjective {
	out := make([]LearningObjective, len(v.objectives))
	copy(out, v.objectives)
	return out
}

// Sections returns a copy of sections.
func (v LessonVersion) Sections() []Section {
	out := make([]Section, len(v.sections))
	copy(out, v.sections)
	return out
}

// Status returns the lifecycle status.
func (v LessonVersion) Status() VersionStatus { return v.status }

// RejectionReason returns the rejection reason, if any.
func (v LessonVersion) RejectionReason() RejectionReason { return v.rejectionReason }

// CreatedAt returns the create time.
func (v LessonVersion) CreatedAt() time.Time { return v.createdAt }

// UpdatedAt returns the last change time.
func (v LessonVersion) UpdatedAt() time.Time { return v.updatedAt }

// IsPublished reports whether the version is published.
func (v LessonVersion) IsPublished() bool { return v.status == VersionPublished }

func (v LessonVersion) isActiveCandidate() bool {
	return v.status != VersionPublished
}

func (v LessonVersion) ensureDraftMutable() error {
	if v.status == VersionPublished {
		return customerrors.Conflict("lesson_version_published_immutable", "published lesson versions cannot be changed")
	}
	if v.status != VersionDraft {
		return customerrors.Conflict("lesson_version_not_draft", "lesson version content can only be changed while in draft")
	}
	return nil
}

func (v LessonVersion) validateChangeTime(now time.Time) error {
	if now.IsZero() {
		return customerrors.Invalid("lesson_version_timestamp_invalid", "lesson version change time must be set")
	}
	if now.UTC().Before(v.updatedAt) {
		return customerrors.Invalid("lesson_version_timestamp_invalid", "lesson version change time is before the last change")
	}
	return nil
}

func (v LessonVersion) touch(now time.Time) (LessonVersion, error) {
	if err := v.validateChangeTime(now); err != nil {
		return LessonVersion{}, err
	}
	next := v.copy()
	next.updatedAt = now.UTC()
	return next, nil
}

func (v LessonVersion) copy() LessonVersion {
	next := v
	next.objectives = v.Objectives()
	next.sections = make([]Section, len(v.sections))
	for i, s := range v.sections {
		next.sections[i] = Section{id: s.id, title: s.title, position: s.position, blocks: s.Blocks()}
	}
	return next
}

func validateVersionReadyForReview(title VersionTitle, intro Introduction, objectives []LearningObjective, sections []Section) error {
	if title.IsZero() {
		return customerrors.Invalid("lesson_version_title_invalid", "lesson version title must be set")
	}
	if intro.IsEmpty() {
		return customerrors.Invalid("lesson_version_introduction_invalid", "lesson introduction must not be empty before submission")
	}
	if len(objectives) == 0 {
		return customerrors.Invalid("lesson_objective_required", "at least one learning objective is required before submission")
	}
	if len(sections) == 0 {
		return customerrors.Invalid("lesson_section_required", "at least one section is required before submission")
	}
	// sections must have contiguous positions (should already hold) and at least? blocks not required by spec but sections exist.
	// Also validate section/block invariants.
	seenSec := make(map[string]struct{}, len(sections))
	for i, s := range sections {
		if s.ID().IsZero() || s.Title().IsZero() {
			return customerrors.Invalid("lesson_section_invalid", "section must have an id and title")
		}
		if s.Position().Int() != i+1 {
			return customerrors.Invalid("lesson_section_position_invalid", "section positions must be unique and contiguous starting at 1")
		}
		key := s.ID().String()
		if _, exists := seenSec[key]; exists {
			return customerrors.Invalid("lesson_section_duplicate", "section ids must be unique within a version")
		}
		seenSec[key] = struct{}{}
		seenBlocks := make(map[string]struct{}, len(s.Blocks()))
		for _, b := range s.Blocks() {
			if b.ID().IsZero() {
				return customerrors.Invalid("lesson_block_id_invalid", "content block id must be set")
			}
			bkey := b.ID().String()
			if _, exists := seenBlocks[bkey]; exists {
				return customerrors.Invalid("lesson_block_duplicate", "content block ids must be unique within a version")
			}
			seenBlocks[bkey] = struct{}{}
		}
	}
	seenObj := make(map[string]struct{}, len(objectives))
	for _, o := range objectives {
		if o.ID().IsZero() {
			return customerrors.Invalid("lesson_objective_id_invalid", "learning objective id must be set")
		}
		key := o.ID().String()
		if _, exists := seenObj[key]; exists {
			return customerrors.Invalid("lesson_objective_duplicate", "learning objective ids must be unique within a version")
		}
		seenObj[key] = struct{}{}
	}
	return nil
}
