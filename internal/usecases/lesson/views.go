package lesson

import (
	domainlesson "github.com/seplatform/backend/internal/domain/lesson"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
)

func detailView(stored outbound.StoredLesson) inbound.LessonDetailView {
	l := stored.Lesson
	versions := l.Versions()
	views := make([]inbound.LessonVersionView, 0, len(versions))
	for _, v := range versions {
		views = append(views, versionView(v))
	}

	var published *int
	if current, ok := l.CurrentPublishedVersion(); ok {
		n := current.Number().Int()
		published = &n
	}

	return inbound.LessonDetailView{
		ID:                      l.ID().String(),
		ChapterID:               l.ChapterID().String(),
		CourseID:                stored.CourseID,
		Position:                l.Position().Int(),
		Version:                 stored.Version,
		CurrentPublishedVersion: published,
		Versions:                views,
		CreatedAt:               l.CreatedAt(),
		UpdatedAt:               l.UpdatedAt(),
	}
}

func listItem(stored outbound.StoredLesson) inbound.LessonListItem {
	l := stored.Lesson
	numbers := make([]int, 0, len(l.Versions()))
	for _, v := range l.Versions() {
		numbers = append(numbers, v.Number().Int())
	}
	var published *int
	if current, ok := l.CurrentPublishedVersion(); ok {
		n := current.Number().Int()
		published = &n
	}
	return inbound.LessonListItem{
		ID:                      l.ID().String(),
		ChapterID:               l.ChapterID().String(),
		Position:                l.Position().Int(),
		Version:                 stored.Version,
		CurrentPublishedVersion: published,
		VersionNumbers:          numbers,
		CreatedAt:               l.CreatedAt(),
		UpdatedAt:               l.UpdatedAt(),
	}
}

func versionView(v domainlesson.LessonVersion) inbound.LessonVersionView {
	return inbound.LessonVersionView{
		Number:          v.Number().Int(),
		Title:           v.Title().String(),
		Introduction:    v.Introduction().String(),
		Status:          string(v.Status()),
		RejectionReason: v.RejectionReason().String(),
		Objectives:      objectiveViews(v.Objectives()),
		Sections:        sectionViews(v.Sections()),
		CreatedAt:       v.CreatedAt(),
		UpdatedAt:       v.UpdatedAt(),
	}
}

func objectiveViews(objectives []domainlesson.LearningObjective) []inbound.LessonObjectiveView {
	out := make([]inbound.LessonObjectiveView, 0, len(objectives))
	for _, o := range objectives {
		out = append(out, inbound.LessonObjectiveView{
			ID:          o.ID().String(),
			Description: o.Description().String(),
			Level:       string(o.Level()),
		})
	}
	return out
}

func sectionViews(sections []domainlesson.Section) []inbound.LessonSectionView {
	out := make([]inbound.LessonSectionView, 0, len(sections))
	for _, s := range sections {
		blocks := s.Blocks()
		blockViews := make([]inbound.LessonBlockView, 0, len(blocks))
		for _, b := range blocks {
			blockViews = append(blockViews, inbound.LessonBlockView{
				ID:       b.ID().String(),
				Type:     string(b.Type()),
				Content:  b.Content().String(),
				Position: b.Position().Int(),
				Metadata: inbound.LessonBlockMetadataView{
					Language: b.Metadata().Language(),
					Caption:  b.Metadata().Caption(),
					AltText:  b.Metadata().AltText(),
					Format:   b.Metadata().Format(),
				},
			})
		}
		out = append(out, inbound.LessonSectionView{
			ID:       s.ID().String(),
			Title:    s.Title().String(),
			Position: s.Position().Int(),
			Blocks:   blockViews,
		})
	}
	return out
}

// publicDetailView returns the current published version only. It holds no
// rejection reason, no review state, no old versions and no aggregate version.
func publicDetailView(stored outbound.StoredLesson) (inbound.PublicLessonDetailView, bool) {
	l := stored.Lesson
	if l == nil {
		return inbound.PublicLessonDetailView{}, false
	}
	current, ok := l.CurrentPublishedVersion()
	if !ok {
		return inbound.PublicLessonDetailView{}, false
	}
	return inbound.PublicLessonDetailView{
		ID:               l.ID().String(),
		CourseID:         stored.CourseID,
		ChapterID:        l.ChapterID().String(),
		Title:            current.Title().String(),
		Introduction:     current.Introduction().String(),
		PublishedVersion: current.Number().Int(),
		Objectives:       objectiveViews(current.Objectives()),
		Sections:         sectionViews(current.Sections()),
		UpdatedAt:        current.UpdatedAt(),
	}, true
}
