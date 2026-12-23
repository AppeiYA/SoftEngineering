package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	domaincourse "github.com/seplatform/backend/internal/domain/course"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// PublishedCourseRepository is the PostgreSQL implementation of
// outbound.PublishedCourseReader.
//
// Every query filters on status = 'published' inside the adapter. A caller
// cannot pass a status and cannot read a draft. Each read runs in one
// read-only REPEATABLE READ transaction, so the course and its chapters come
// from the same snapshot.
type PublishedCourseRepository struct {
	db DB
}

var _ outbound.PublishedCourseReader = (*PublishedCourseRepository)(nil)

// NewPublishedCourseRepository builds the adapter around a database handle.
func NewPublishedCourseRepository(db DB) *PublishedCourseRepository {
	return &PublishedCourseRepository{db: db}
}

const selectPublishedCourseSQL = `
SELECT id, COALESCE(owner_id, ''), title, summary, status, version, created_at, updated_at
  FROM courses
 WHERE id = $1 AND status = 'published'`

const selectPublishedCoursePageSQL = `
SELECT id, COALESCE(owner_id, ''), title, summary, status, version, created_at, updated_at
  FROM courses
 WHERE status = 'published'
 ORDER BY created_at DESC, id
 LIMIT $1 OFFSET $2`

const countPublishedCoursesSQL = `SELECT count(*) FROM courses WHERE status = 'published'`

// ListPublished loads one page of published courses, newest first, and the
// total count from the same snapshot. Each item carries the stored version
// and its chapters, like CourseRepository.List.
func (r *PublishedCourseRepository) ListPublished(ctx context.Context, filter outbound.CourseFilter) ([]outbound.StoredCourse, int, error) {
	if filter.Limit < 1 {
		return nil, 0, fmt.Errorf("postgres: list limit must be positive, got %d", filter.Limit)
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	items := make([]outbound.StoredCourse, 0, filter.Limit)
	total := 0

	err := readTx(ctx, r.db, func(tx pgx.Tx) error {
		page, err := queryCoursePageWith(ctx, tx, selectPublishedCoursePageSQL, filter.Limit, filter.Offset)
		if err != nil {
			return err
		}

		if err := tx.QueryRow(ctx, countPublishedCoursesSQL).Scan(&total); err != nil {
			return fmt.Errorf("postgres: count published courses: %w", err)
		}

		ids := make([]string, 0, len(page))
		for _, row := range page {
			ids = append(ids, row.id)
		}

		byCourse, err := queryChaptersForCourses(ctx, tx, ids)
		if err != nil {
			return err
		}

		for _, row := range page {
			c, err := buildCourse(row, byCourse[row.id])
			if err != nil {
				return err
			}
			items = append(items, outbound.StoredCourse{Course: c, Version: row.version})
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// FindPublishedByID loads one published course and its chapters. A missing
// course and a draft course both return outbound.ErrCourseNotFound.
func (r *PublishedCourseRepository) FindPublishedByID(ctx context.Context, id domaincourse.ID) (outbound.StoredCourse, error) {
	var stored outbound.StoredCourse

	err := readTx(ctx, r.db, func(tx pgx.Tx) error {
		row, err := scanCourse(tx.QueryRow(ctx, selectPublishedCourseSQL, id.String()))
		if errors.Is(err, pgx.ErrNoRows) {
			return outbound.ErrCourseNotFound
		}
		if err != nil {
			return fmt.Errorf("postgres: select published course %q: %w", id.String(), err)
		}

		chapters, err := queryChapters(ctx, tx, id.String())
		if err != nil {
			return err
		}
		c, err := buildCourse(row, chapters)
		if err != nil {
			return err
		}

		stored = outbound.StoredCourse{Course: c, Version: row.version}
		return nil
	})
	if err != nil {
		return outbound.StoredCourse{}, err
	}
	return stored, nil
}

// queryCoursePageWith runs a select that returns course rows. The query
// carries its own status filter, so callers cannot widen the result set.
func queryCoursePageWith(ctx context.Context, tx pgx.Tx, query string, args ...any) ([]courseRow, error) {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: select course page: %w", err)
	}
	defer rows.Close()

	page := make([]courseRow, 0, 8)
	for rows.Next() {
		row, err := scanCourse(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan course row: %w", err)
		}
		page = append(page, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read course page: %w", err)
	}
	return page, nil
}
