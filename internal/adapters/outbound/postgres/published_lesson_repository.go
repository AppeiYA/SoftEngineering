package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	domainlesson "github.com/seplatform/backend/internal/domain/lesson"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// PublishedLessonRepository is the PostgreSQL implementation of
// outbound.PublishedLessonReader.
//
// Every query requires the lesson to have a current published version, the
// chapter to be published, the course to be published and the lesson to
// belong to that course and chapter. A caller cannot read a draft or an old
// version through this port.
type PublishedLessonRepository struct {
	db DB
}

var _ outbound.PublishedLessonReader = (*PublishedLessonRepository)(nil)

// NewPublishedLessonRepository builds the adapter around a database handle.
func NewPublishedLessonRepository(db DB) *PublishedLessonRepository {
	return &PublishedLessonRepository{db: db}
}

const publishedLessonJoin = `
  FROM lessons l
  JOIN course_chapters ch ON ch.course_id = l.course_id AND ch.id = l.chapter_id
  JOIN courses c ON c.id = l.course_id`

const selectPublishedLessonPageByChapterSQL = `
SELECT l.id, l.course_id, l.chapter_id, l.position, l.current_published_version, l.version, l.created_at, l.updated_at` + publishedLessonJoin + `
 WHERE l.course_id = $1 AND l.chapter_id = $2
   AND l.current_published_version IS NOT NULL
   AND c.status = 'published' AND ch.status = 'published'
 ORDER BY l.position, l.id
 LIMIT $3 OFFSET $4`

const countPublishedLessonsByChapterSQL = `
SELECT count(*)` + publishedLessonJoin + `
 WHERE l.course_id = $1 AND l.chapter_id = $2
   AND l.current_published_version IS NOT NULL
   AND c.status = 'published' AND ch.status = 'published'`

const selectPublishedLessonByIDSQL = `
SELECT l.id, l.course_id, l.chapter_id, l.position, l.current_published_version, l.version, l.created_at, l.updated_at` + publishedLessonJoin + `
 WHERE l.id = $1
   AND l.current_published_version IS NOT NULL
   AND c.status = 'published' AND ch.status = 'published'`

// ListPublishedByChapter loads one page of published lessons of a chapter in
// a published course and the total count from the same snapshot.
func (r *PublishedLessonRepository) ListPublishedByChapter(ctx context.Context, courseID string, chapterID domainlesson.ChapterID, filter outbound.LessonFilter) ([]outbound.StoredLesson, int, error) {
	if filter.Limit < 1 {
		return nil, 0, fmt.Errorf("postgres: list limit must be positive, got %d", filter.Limit)
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	items := make([]outbound.StoredLesson, 0, filter.Limit)
	total := 0

	err := readTx(ctx, r.db, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectPublishedLessonPageByChapterSQL, courseID, chapterID.String(), filter.Limit, filter.Offset)
		if err != nil {
			return fmt.Errorf("postgres: select published lesson page: %w", err)
		}
		page := make([]lessonRow, 0, filter.Limit)
		for rows.Next() {
			row, err := scanLesson(rows)
			if err != nil {
				rows.Close()
				return fmt.Errorf("postgres: scan published lesson row: %w", err)
			}
			page = append(page, row)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return fmt.Errorf("postgres: read published lesson page: %w", err)
		}
		rows.Close()

		if err := tx.QueryRow(ctx, countPublishedLessonsByChapterSQL, courseID, chapterID.String()).Scan(&total); err != nil {
			return fmt.Errorf("postgres: count published lessons: %w", err)
		}
		if len(page) == 0 {
			return nil
		}

		loaded, err := loadStoredLessons(ctx, tx, page)
		if err != nil {
			return err
		}
		items = append(items, loaded...)
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// FindPublishedByID loads one published lesson. A missing lesson, an
// unpublished lesson, a draft chapter or a draft course all return
// outbound.ErrLessonNotFound.
func (r *PublishedLessonRepository) FindPublishedByID(ctx context.Context, id domainlesson.ID) (outbound.StoredLesson, error) {
	var stored outbound.StoredLesson

	err := readTx(ctx, r.db, func(tx pgx.Tx) error {
		row, err := scanLesson(tx.QueryRow(ctx, selectPublishedLessonByIDSQL, id.String()))
		if errors.Is(err, pgx.ErrNoRows) {
			return outbound.ErrLessonNotFound
		}
		if err != nil {
			return fmt.Errorf("postgres: select published lesson %q: %w", id.String(), err)
		}

		loaded, err := loadStoredLessons(ctx, tx, []lessonRow{row})
		if err != nil {
			return err
		}
		stored = loaded[0]
		return nil
	})
	if err != nil {
		return outbound.StoredLesson{}, err
	}
	return stored, nil
}

// loadStoredLessons loads the nested records of a page of lesson rows in
// batch queries and rebuilds each aggregate.
func loadStoredLessons(ctx context.Context, tx pgx.Tx, page []lessonRow) ([]outbound.StoredLesson, error) {
	ids := make([]string, 0, len(page))
	for _, row := range page {
		ids = append(ids, row.id)
	}
	versionsByLesson, err := queryVersionsByLessonIDs(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	objectivesByVersion, err := queryObjectivesByLessonIDs(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	sectionsByVersion, err := querySectionsByLessonIDs(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	blocksBySection, err := queryBlocksByLessonIDs(ctx, tx, ids)
	if err != nil {
		return nil, err
	}

	out := make([]outbound.StoredLesson, 0, len(page))
	for _, row := range page {
		lesson, err := buildLessonAggregate(row, versionsByLesson[row.id], objectivesByVersion, sectionsByVersion, blocksBySection)
		if err != nil {
			return nil, err
		}
		out = append(out, outbound.StoredLesson{Lesson: lesson, Version: row.version, CourseID: row.courseID})
	}
	return out, nil
}
