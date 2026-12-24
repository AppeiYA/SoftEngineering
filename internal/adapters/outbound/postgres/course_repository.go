package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/seplatform/backend/internal/domain/chapter"
	domaincourse "github.com/seplatform/backend/internal/domain/course"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// CourseRepository is the PostgreSQL implementation of
// outbound.CourseRepository.
//
// A course and its chapters live in two tables. Every write covers both tables
// in one transaction, and every read runs in one read-only REPEATABLE READ
// transaction, so the two queries of one load see the same snapshot.
//
// Update keeps the row only while its version still matches the loaded
// version. A mismatch returns outbound.ErrCourseConflict and rolls back the
// whole transaction, chapter rows included.
//
// Chapters are reconciled by their stable IDs: kept chapters are updated in
// place, new chapters are inserted, and only chapters gone from the aggregate
// are deleted. A removed chapter that still has lessons fails on the lessons
// foreign key (SQL state 23503) and becomes outbound.ErrChapterHasLessons.
type CourseRepository struct {
	db DB
}

var _ outbound.CourseRepository = (*CourseRepository)(nil)

// NewCourseRepository builds the adapter around a database handle.
func NewCourseRepository(db DB) *CourseRepository {
	return &CourseRepository{db: db}
}

const insertCourseSQL = `
INSERT INTO courses (id, owner_id, title, summary, status, version, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, 1, $6, $7)`

const updateCourseSQL = `
UPDATE courses
   SET title = $2, summary = $3, status = $4, updated_at = $5, version = version + 1
 WHERE id = $1 AND version = $6`

const courseExistsSQL = `SELECT EXISTS (SELECT 1 FROM courses WHERE id = $1)`

const selectChapterKeysSQL = `
SELECT id, position
  FROM course_chapters
 WHERE course_id = $1`

const deleteChapterSQL = `
DELETE FROM course_chapters
 WHERE course_id = $1 AND id = $2`

// Positions are unique per course, so kept rows move to temporary positive
// positions before they take their final places. The offset is chosen by the
// caller to be larger than every final position.
const shiftChapterPositionsSQL = `
UPDATE course_chapters
   SET position = position + $2
 WHERE course_id = $1`

const updateChapterSQL = `
UPDATE course_chapters
   SET title = $3, position = $4, status = $5, updated_at = $6
 WHERE course_id = $1 AND id = $2`

const insertChapterSQL = `
INSERT INTO course_chapters (course_id, id, title, position, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)`

const selectCourseSQL = `
SELECT id, COALESCE(owner_id, ''), title, summary, status, version, created_at, updated_at
  FROM courses
 WHERE id = $1`

// The author list is always scoped by owner. The caller passes the owner ID
// from the verified identity, never from the request body.
const selectCoursePageSQL = `
SELECT id, COALESCE(owner_id, ''), title, summary, status, version, created_at, updated_at
  FROM courses
 WHERE owner_id = $3
 ORDER BY created_at DESC, id
 LIMIT $1 OFFSET $2`

const countCoursesSQL = `SELECT count(*) FROM courses WHERE owner_id = $1`

const selectChaptersSQL = `
SELECT id, title, position, status, created_at, updated_at
  FROM course_chapters
 WHERE course_id = $1
 ORDER BY position`

const selectChaptersPageSQL = `
SELECT course_id, id, title, position, status, created_at, updated_at
  FROM course_chapters
 WHERE course_id = ANY($1)
 ORDER BY course_id, position`

// Create inserts the course and every chapter in one transaction. The stored
// version starts at 1. The course must have an owner, and that owner must
// exist in users; the foreign key is the final protection.
func (r *CourseRepository) Create(ctx context.Context, c *domaincourse.Course) error {
	if c == nil {
		return errors.New("postgres: create needs a course")
	}
	if c.OwnerID() == "" {
		return errors.New("postgres: create needs a course owner")
	}

	return r.writeTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insertCourseSQL,
			c.ID().String(),
			c.OwnerID(),
			c.Title().String(),
			c.Summary().String(),
			string(c.Status()),
			c.CreatedAt(),
			c.UpdatedAt(),
		)
		if err != nil {
			return fmt.Errorf("postgres: insert course %q: %w", c.ID().String(), err)
		}
		return insertChapters(ctx, tx, c)
	})
}

// Update saves the course and reconciles its chapters by ID in one
// transaction, but only while the stored version equals stored.Version. A
// missing course returns outbound.ErrCourseNotFound; a newer stored version
// returns outbound.ErrCourseConflict; a removed chapter with lessons returns
// outbound.ErrChapterHasLessons. Each failure leaves the stored rows
// unchanged.
func (r *CourseRepository) Update(ctx context.Context, stored outbound.StoredCourse) error {
	if stored.Course == nil {
		return errors.New("postgres: update needs a course")
	}
	if stored.Version < 1 {
		return fmt.Errorf("postgres: update needs a loaded version, got %d", stored.Version)
	}

	c := stored.Course
	id := c.ID().String()

	return r.writeTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, updateCourseSQL,
			id,
			c.Title().String(),
			c.Summary().String(),
			string(c.Status()),
			c.UpdatedAt(),
			stored.Version,
		)
		if err != nil {
			return fmt.Errorf("postgres: update course %q: %w", id, err)
		}
		if tag.RowsAffected() == 0 {
			var exists bool
			if err := tx.QueryRow(ctx, courseExistsSQL, id).Scan(&exists); err != nil {
				return fmt.Errorf("postgres: check course %q: %w", id, err)
			}
			if !exists {
				return outbound.ErrCourseNotFound
			}
			return outbound.ErrCourseConflict
		}

		return reconcileChapters(ctx, tx, c)
	})
}

// reconcileChapters brings the stored chapter rows in line with the aggregate
// without deleting chapters that are still present, because lessons point at
// them. All SQL runs in the transaction of Update.
func reconcileChapters(ctx context.Context, tx pgx.Tx, c *domaincourse.Course) error {
	courseID := c.ID().String()

	oldPositions, err := queryChapterPositions(ctx, tx, courseID)
	if err != nil {
		return err
	}

	next := c.Chapters()
	nextIDs := make(map[string]struct{}, len(next))
	for _, ch := range next {
		nextIDs[ch.ID().String()] = struct{}{}
	}

	maxOld := 0
	for chID, pos := range oldPositions {
		if pos > maxOld {
			maxOld = pos
		}
		if _, keep := nextIDs[chID]; keep {
			continue
		}
		// A chapter with lessons fails here on the lessons foreign key
		// (ON DELETE RESTRICT, SQL state 23503). The transaction rolls back.
		if _, err := tx.Exec(ctx, deleteChapterSQL, courseID, chID); err != nil {
			if isForeignKeyViolation(err) {
				return fmt.Errorf("postgres: delete chapter %q of %q: %w", chID, courseID, outbound.ErrChapterHasLessons)
			}
			return fmt.Errorf("postgres: delete chapter %q of %q: %w", chID, courseID, err)
		}
	}

	// Move the kept rows out of the way so their final positions cannot
	// collide with a position they or another row still hold. Every kept
	// row is above every final position after the shift.
	hasKept := false
	for chID := range oldPositions {
		if _, keep := nextIDs[chID]; keep {
			hasKept = true
			break
		}
	}
	if hasKept {
		shift := maxOld + len(next) + 1
		if _, err := tx.Exec(ctx, shiftChapterPositionsSQL, courseID, shift); err != nil {
			return fmt.Errorf("postgres: shift chapters of %q: %w", courseID, err)
		}
	}

	for _, ch := range next {
		chID := ch.ID().String()
		_, existed := oldPositions[chID]
		if !existed {
			_, err := tx.Exec(ctx, insertChapterSQL,
				courseID,
				chID,
				ch.Title().String(),
				ch.Position().Int(),
				string(ch.Status()),
				ch.CreatedAt(),
				ch.UpdatedAt(),
			)
			if err != nil {
				return fmt.Errorf("postgres: insert chapter %q: %w", chID, err)
			}
			continue
		}

		_, err := tx.Exec(ctx, updateChapterSQL,
			courseID,
			chID,
			ch.Title().String(),
			ch.Position().Int(),
			string(ch.Status()),
			ch.UpdatedAt(),
		)
		if err != nil {
			return fmt.Errorf("postgres: update chapter %q: %w", chID, err)
		}
	}
	return nil
}

func queryChapterPositions(ctx context.Context, tx pgx.Tx, courseID string) (map[string]int, error) {
	rows, err := tx.Query(ctx, selectChapterKeysSQL, courseID)
	if err != nil {
		return nil, fmt.Errorf("postgres: select chapter keys of %q: %w", courseID, err)
	}
	defer rows.Close()

	positions := make(map[string]int, 8)
	for rows.Next() {
		var (
			id       string
			position int
		)
		if err := rows.Scan(&id, &position); err != nil {
			return nil, fmt.Errorf("postgres: scan chapter key of %q: %w", courseID, err)
		}
		positions[id] = position
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read chapter keys of %q: %w", courseID, err)
	}
	return positions, nil
}

func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

// FindByID loads the course and its chapters from one snapshot.
func (r *CourseRepository) FindByID(ctx context.Context, id domaincourse.ID) (outbound.StoredCourse, error) {
	var stored outbound.StoredCourse

	err := r.readTx(ctx, func(tx pgx.Tx) error {
		row, err := scanCourse(tx.QueryRow(ctx, selectCourseSQL, id.String()))
		if errors.Is(err, pgx.ErrNoRows) {
			return outbound.ErrCourseNotFound
		}
		if err != nil {
			return fmt.Errorf("postgres: select course %q: %w", id.String(), err)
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

// List loads one page of courses, newest first, and the total count from the
// same snapshot. Each item carries the stored version. Chapters are read in
// one extra query for the whole page and grouped in Go, so a page costs three
// queries whatever its size.
func (r *CourseRepository) List(ctx context.Context, filter outbound.CourseFilter) ([]outbound.StoredCourse, int, error) {
	if filter.OwnerID == "" {
		return nil, 0, errors.New("postgres: author course list needs an owner")
	}
	if filter.Limit < 1 {
		return nil, 0, fmt.Errorf("postgres: list limit must be positive, got %d", filter.Limit)
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	items := make([]outbound.StoredCourse, 0, filter.Limit)
	total := 0

	err := r.readTx(ctx, func(tx pgx.Tx) error {
		page, err := queryCoursePage(ctx, tx, filter)
		if err != nil {
			return err
		}

		if err := tx.QueryRow(ctx, countCoursesSQL, filter.OwnerID).Scan(&total); err != nil {
			return fmt.Errorf("postgres: count courses: %w", err)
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

// writeTx runs fn in a read-write transaction. A failure rolls back every
// change, so a refused version check never leaves a half-written aggregate.
func (r *CourseRepository) writeTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("postgres: begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("postgres: commit transaction: %w", err)
	}
	return nil
}

// readTx runs fn in a read-only REPEATABLE READ transaction, so several
// queries of one load read the same snapshot.
func (r *CourseRepository) readTx(ctx context.Context, fn func(pgx.Tx) error) error {
	return readTx(ctx, r.db, fn)
}

// readTx runs fn in a read-only REPEATABLE READ transaction on db. The
// CourseRepository and PublishedCourseRepository share it.
func readTx(ctx context.Context, db DB, fn func(pgx.Tx) error) error {
	tx, err := db.BeginTx(ctx, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	})
	if err != nil {
		return fmt.Errorf("postgres: begin read transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("postgres: commit read transaction: %w", err)
	}
	return nil
}

func insertChapters(ctx context.Context, tx pgx.Tx, c *domaincourse.Course) error {
	for _, ch := range c.Chapters() {
		_, err := tx.Exec(ctx, insertChapterSQL,
			c.ID().String(),
			ch.ID().String(),
			ch.Title().String(),
			ch.Position().Int(),
			string(ch.Status()),
			ch.CreatedAt(),
			ch.UpdatedAt(),
		)
		if err != nil {
			return fmt.Errorf("postgres: insert chapter %q: %w", ch.ID().String(), err)
		}
	}
	return nil
}

// courseRow is one row of the courses table, before it becomes an aggregate.
type courseRow struct {
	id        string
	ownerID   string
	title     string
	summary   string
	status    string
	version   int64
	createdAt time.Time
	updatedAt time.Time
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanCourse(row rowScanner) (courseRow, error) {
	var r courseRow
	err := row.Scan(&r.id, &r.ownerID, &r.title, &r.summary, &r.status, &r.version, &r.createdAt, &r.updatedAt)
	return r, err
}

func queryCoursePage(ctx context.Context, tx pgx.Tx, filter outbound.CourseFilter) ([]courseRow, error) {
	return queryCoursePageWith(ctx, tx, selectCoursePageSQL, filter.Limit, filter.Offset, filter.OwnerID)
}

func queryChapters(ctx context.Context, tx pgx.Tx, courseID string) ([]chapter.Chapter, error) {
	rows, err := tx.Query(ctx, selectChaptersSQL, courseID)
	if err != nil {
		return nil, fmt.Errorf("postgres: select chapters of %q: %w", courseID, err)
	}
	defer rows.Close()

	chapters := make([]chapter.Chapter, 0, 8)
	for rows.Next() {
		var (
			id        string
			title     string
			position  int
			status    string
			createdAt time.Time
			updatedAt time.Time
		)
		if err := rows.Scan(&id, &title, &position, &status, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("postgres: scan chapter of %q: %w", courseID, err)
		}
		ch, err := buildChapter(courseID, id, title, position, status, createdAt, updatedAt)
		if err != nil {
			return nil, err
		}
		chapters = append(chapters, ch)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read chapters of %q: %w", courseID, err)
	}
	return chapters, nil
}

func queryChaptersForCourses(ctx context.Context, tx pgx.Tx, courseIDs []string) (map[string][]chapter.Chapter, error) {
	byCourse := make(map[string][]chapter.Chapter, len(courseIDs))
	if len(courseIDs) == 0 {
		return byCourse, nil
	}

	rows, err := tx.Query(ctx, selectChaptersPageSQL, courseIDs)
	if err != nil {
		return nil, fmt.Errorf("postgres: select chapters of %d courses: %w", len(courseIDs), err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			courseID  string
			id        string
			title     string
			position  int
			status    string
			createdAt time.Time
			updatedAt time.Time
		)
		if err := rows.Scan(&courseID, &id, &title, &position, &status, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("postgres: scan chapter row: %w", err)
		}
		ch, err := buildChapter(courseID, id, title, position, status, createdAt, updatedAt)
		if err != nil {
			return nil, err
		}
		byCourse[courseID] = append(byCourse[courseID], ch)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read chapter rows: %w", err)
	}
	return byCourse, nil
}

// buildCourse turns stored rows back into an aggregate through Restore, so
// every domain rule is checked again on the way in.
func buildCourse(row courseRow, chapters []chapter.Chapter) (*domaincourse.Course, error) {
	id, err := domaincourse.NewID(row.id)
	if err != nil {
		return nil, fmt.Errorf("postgres: course %q: %w", row.id, err)
	}
	title, err := domaincourse.NewTitle(row.title)
	if err != nil {
		return nil, fmt.Errorf("postgres: course %q: %w", row.id, err)
	}
	summary, err := domaincourse.NewSummary(row.summary)
	if err != nil {
		return nil, fmt.Errorf("postgres: course %q: %w", row.id, err)
	}

	c, err := domaincourse.Restore(id, row.ownerID, title, summary, domaincourse.Status(row.status), chapters, row.createdAt, row.updatedAt)
	if err != nil {
		return nil, fmt.Errorf("postgres: course %q: %w", row.id, err)
	}
	return c, nil
}

func buildChapter(courseID, rawID, rawTitle string, position int, status string, createdAt, updatedAt time.Time) (chapter.Chapter, error) {
	id, err := chapter.NewID(rawID)
	if err != nil {
		return chapter.Chapter{}, fmt.Errorf("postgres: course %q chapter %q: %w", courseID, rawID, err)
	}
	title, err := chapter.NewTitle(rawTitle)
	if err != nil {
		return chapter.Chapter{}, fmt.Errorf("postgres: course %q chapter %q: %w", courseID, rawID, err)
	}
	place, err := chapter.NewPosition(position)
	if err != nil {
		return chapter.Chapter{}, fmt.Errorf("postgres: course %q chapter %q: %w", courseID, rawID, err)
	}

	ch, err := chapter.Restore(id, title, place, chapter.Status(status), createdAt, updatedAt)
	if err != nil {
		return chapter.Chapter{}, fmt.Errorf("postgres: course %q chapter %q: %w", courseID, rawID, err)
	}
	return ch, nil
}
