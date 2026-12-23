// Package catalog holds the public read use cases for published courses.
//
// The public side is separate from the authoring side in usecases/course:
// these use cases only read through the PublishedCourseReader port, which
// returns published courses and nothing else. No status filter is passed by
// the caller. The use cases also refuse a non-published course in case a
// reader adapter breaks its contract, so a draft never reaches a public view.
package catalog

import (
	"github.com/seplatform/backend/internal/domain/chapter"
	domaincourse "github.com/seplatform/backend/internal/domain/course"
	"github.com/seplatform/backend/internal/ports/inbound"
)

const (
	defaultPage     = 1
	defaultPageSize = 20
	maxPageSize     = 100
)

func publicListItem(c *domaincourse.Course) inbound.PublicCourseListItem {
	return inbound.PublicCourseListItem{
		ID:           c.ID().String(),
		Title:        c.Title().String(),
		Summary:      c.Summary().String(),
		ChapterCount: c.ChapterCount(),
		UpdatedAt:    c.UpdatedAt(),
	}
}

func publicDetailView(c *domaincourse.Course) inbound.PublicCourseDetailView {
	chapters := c.Chapters()
	views := make([]inbound.PublicChapterView, 0, len(chapters))
	for _, ch := range chapters {
		views = append(views, publicChapterView(ch))
	}

	return inbound.PublicCourseDetailView{
		ID:        c.ID().String(),
		Title:     c.Title().String(),
		Summary:   c.Summary().String(),
		Chapters:  views,
		UpdatedAt: c.UpdatedAt(),
	}
}

func publicChapterView(ch chapter.Chapter) inbound.PublicChapterView {
	return inbound.PublicChapterView{
		ID:       ch.ID().String(),
		Title:    ch.Title().String(),
		Position: ch.Position().Int(),
	}
}
