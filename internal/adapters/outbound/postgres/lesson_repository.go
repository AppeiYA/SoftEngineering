package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	domainlesson "github.com/seplatform/backend/internal/domain/lesson"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// LessonRepository is the PostgreSQL implementation of
// outbound.LessonRepository.
//
// A lesson and its nested records live in separate tables. Every write covers
// the whole aggregate in one transaction, and every read runs in one read-only
// REPEATABLE READ transaction so all queries see the same snapshot.
//
// Update keeps the row only while its version still matches the loaded
// version. A mismatch returns outbound.ErrLessonConflict and rolls back the
// whole transaction.
type LessonRepository struct {
	db DB
}

var _ outbound.LessonRepository = (*LessonRepository)(nil)

// NewLessonRepository builds the adapter around a database handle.
func NewLessonRepository(db DB) *LessonRepository {
	return &LessonRepository{db: db}
}

const insertLessonSQL = `
INSERT INTO lessons (id, course_id, chapter_id, position, current_published_version, version, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, 1, $6, $7)`

const updateLessonSQL = `
UPDATE lessons
   SET course_id = $2,
       chapter_id = $3,
       position = $4,
       current_published_version = $5,
       updated_at = $6,
       version = version + 1
 WHERE id = $1 AND version = $7`

const lessonExistsSQL = `SELECT EXISTS (SELECT 1 FROM lessons WHERE id = $1)`

const selectLessonSQL = `
SELECT id, course_id, chapter_id, position, current_published_version, version, created_at, updated_at
  FROM lessons
 WHERE id = $1`

const selectLessonPageByChapterSQL = `
SELECT id, course_id, chapter_id, position, current_published_version, version, created_at, updated_at
  FROM lessons
 WHERE chapter_id = $1
 ORDER BY position, id
 LIMIT $2 OFFSET $3`

const countLessonsByChapterSQL = `SELECT count(*) FROM lessons WHERE chapter_id = $1`

const selectLessonPageByCourseChapterSQL = `
SELECT id, course_id, chapter_id, position, current_published_version, version, created_at, updated_at
  FROM lessons
 WHERE course_id = $1 AND chapter_id = $2
 ORDER BY position, id
 LIMIT $3 OFFSET $4`

const countLessonsByCourseChapterSQL = `SELECT count(*) FROM lessons WHERE course_id = $1 AND chapter_id = $2`

const selectChapterCourseSQL = `SELECT course_id FROM course_chapters WHERE id = $1 ORDER BY course_id`
const selectLessonCourseIDSQL = `SELECT course_id FROM lessons WHERE id = $1`

// Update reconciles the child rows of a lesson instead of deleting and
// reinserting them. Rows are matched by their natural keys, kept rows update
// their fields in place, new rows are inserted and only removed rows are
// deleted. Position columns are unique per parent, so every stage first moves
// the stored positions above every final position.
const lessonPositionOffset = 1_000_000

const selectVersionNumbersSQL = `SELECT version_number FROM lesson_versions WHERE lesson_id = $1`
const deleteVersionSQL = `DELETE FROM lesson_versions WHERE lesson_id = $1 AND version_number = $2`

const upsertVersionSQL = `
INSERT INTO lesson_versions (lesson_id, version_number, title, introduction, status, rejection_reason, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (lesson_id, version_number) DO UPDATE
   SET title = EXCLUDED.title,
       introduction = EXCLUDED.introduction,
       status = EXCLUDED.status,
       rejection_reason = EXCLUDED.rejection_reason,
       updated_at = EXCLUDED.updated_at`

const selectObjectiveIDsSQL = `SELECT version_number, id FROM learning_objectives WHERE lesson_id = $1`
const deleteObjectiveSQL = `DELETE FROM learning_objectives WHERE lesson_id = $1 AND version_number = $2 AND id = $3`
const offsetObjectivePositionsSQL = `UPDATE learning_objectives SET position = position + $2 WHERE lesson_id = $1`

const upsertObjectiveSQL = `
INSERT INTO learning_objectives (lesson_id, version_number, id, description, cognitive_level, position)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (lesson_id, version_number, id) DO UPDATE
   SET description = EXCLUDED.description,
       cognitive_level = EXCLUDED.cognitive_level,
       position = EXCLUDED.position`

const selectSectionIDsSQL = `SELECT version_number, id FROM lesson_sections WHERE lesson_id = $1`
const deleteSectionSQL = `DELETE FROM lesson_sections WHERE lesson_id = $1 AND version_number = $2 AND id = $3`
const offsetSectionPositionsSQL = `UPDATE lesson_sections SET position = position + $2 WHERE lesson_id = $1`

const upsertSectionSQL = `
INSERT INTO lesson_sections (lesson_id, version_number, id, title, position)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (lesson_id, version_number, id) DO UPDATE
   SET title = EXCLUDED.title,
       position = EXCLUDED.position`

const selectBlockIDsSQL = `SELECT version_number, id FROM content_blocks WHERE lesson_id = $1`
const deleteBlockSQL = `DELETE FROM content_blocks WHERE lesson_id = $1 AND version_number = $2 AND id = $3`
const offsetBlockPositionsSQL = `UPDATE content_blocks SET position = position + $2 WHERE lesson_id = $1`

const upsertBlockSQL = `
INSERT INTO content_blocks (
	lesson_id, version_number, section_id, id, block_type, content, position,
	metadata_language, metadata_caption, metadata_alt_text, metadata_format
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (lesson_id, version_number, id) DO UPDATE
   SET section_id = EXCLUDED.section_id,
       block_type = EXCLUDED.block_type,
       content = EXCLUDED.content,
       position = EXCLUDED.position,
       metadata_language = EXCLUDED.metadata_language,
       metadata_caption = EXCLUDED.metadata_caption,
       metadata_alt_text = EXCLUDED.metadata_alt_text,
       metadata_format = EXCLUDED.metadata_format`

const insertVersionSQL = `
INSERT INTO lesson_versions (lesson_id, version_number, title, introduction, status, rejection_reason, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

const insertObjectiveSQL = `
INSERT INTO learning_objectives (lesson_id, version_number, id, description, cognitive_level, position)
VALUES ($1, $2, $3, $4, $5, $6)`

const insertSectionSQL = `
INSERT INTO lesson_sections (lesson_id, version_number, id, title, position)
VALUES ($1, $2, $3, $4, $5)`

const insertBlockSQL = `
INSERT INTO content_blocks (
	lesson_id, version_number, section_id, id, block_type, content, position,
	metadata_language, metadata_caption, metadata_alt_text, metadata_format
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`

const selectVersionsSQL = `
SELECT version_number, title, introduction, status, rejection_reason, created_at, updated_at
  FROM lesson_versions
 WHERE lesson_id = $1
 ORDER BY version_number`

const selectVersionsByLessonIDsSQL = `
SELECT lesson_id, version_number, title, introduction, status, rejection_reason, created_at, updated_at
  FROM lesson_versions
 WHERE lesson_id = ANY($1)
 ORDER BY lesson_id, version_number`

const selectObjectivesSQL = `
SELECT version_number, id, description, cognitive_level, position
  FROM learning_objectives
 WHERE lesson_id = $1
 ORDER BY version_number, position`

const selectObjectivesByLessonIDsSQL = `
SELECT lesson_id, version_number, id, description, cognitive_level, position
  FROM learning_objectives
 WHERE lesson_id = ANY($1)
 ORDER BY lesson_id, version_number, position`

const selectSectionsSQL = `
SELECT version_number, id, title, position
  FROM lesson_sections
 WHERE lesson_id = $1
 ORDER BY version_number, position`

const selectSectionsByLessonIDsSQL = `
SELECT lesson_id, version_number, id, title, position
  FROM lesson_sections
 WHERE lesson_id = ANY($1)
 ORDER BY lesson_id, version_number, position`

const selectBlocksSQL = `
SELECT version_number, section_id, id, block_type, content, position, metadata_language, metadata_caption, metadata_alt_text, metadata_format
  FROM content_blocks
 WHERE lesson_id = $1
 ORDER BY version_number, section_id, position`

const selectBlocksByLessonIDsSQL = `
SELECT lesson_id, version_number, section_id, id, block_type, content, position, metadata_language, metadata_caption, metadata_alt_text, metadata_format
  FROM content_blocks
 WHERE lesson_id = ANY($1)
 ORDER BY lesson_id, version_number, section_id, position`

// Create inserts the lesson and every nested record in one transaction. The
// stored version starts at 1.
func (r *LessonRepository) Create(ctx context.Context, l *domainlesson.Lesson) error {
	if l == nil {
		return errors.New("postgres: create needs a lesson")
	}

	return r.writeTx(ctx, func(tx pgx.Tx) error {
		courseID, err := resolveCourseID(ctx, tx, l.ChapterID().String(), "")
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, insertLessonSQL,
			l.ID().String(),
			courseID,
			l.ChapterID().String(),
			l.Position().Int(),
			nullableInt(currentPublishedVersionNumber(l)),
			l.CreatedAt(),
			l.UpdatedAt(),
		)
		if err != nil {
			return fmt.Errorf("postgres: insert lesson %q: %w", l.ID().String(), err)
		}
		return insertLessonAggregate(ctx, tx, l)
	})
}

// Update writes the lesson and reconciles its nested records in one
// transaction, but only while the stored version equals stored.Version. Kept
// rows update their fields in place; only removed rows are deleted, so tables
// that reference a lesson version, section or block keep their foreign keys. A
// missing lesson returns outbound.ErrLessonNotFound; a newer stored version
// returns outbound.ErrLessonConflict and leaves the stored rows unchanged.
func (r *LessonRepository) Update(ctx context.Context, stored outbound.StoredLesson) error {
	if stored.Lesson == nil {
		return errors.New("postgres: update needs a lesson")
	}
	if stored.Version < 1 {
		return fmt.Errorf("postgres: update needs a loaded version, got %d", stored.Version)
	}

	l := stored.Lesson
	id := l.ID().String()

	return r.writeTx(ctx, func(tx pgx.Tx) error {
		courseID, err := resolveCourseID(ctx, tx, l.ChapterID().String(), id)
		if err != nil {
			return err
		}

		tag, err := tx.Exec(ctx, updateLessonSQL,
			id,
			courseID,
			l.ChapterID().String(),
			l.Position().Int(),
			nullableInt(currentPublishedVersionNumber(l)),
			l.UpdatedAt(),
			stored.Version,
		)
		if err != nil {
			return fmt.Errorf("postgres: update lesson %q: %w", id, err)
		}
		if tag.RowsAffected() == 0 {
			var exists bool
			if err := tx.QueryRow(ctx, lessonExistsSQL, id).Scan(&exists); err != nil {
				return fmt.Errorf("postgres: check lesson %q: %w", id, err)
			}
			if !exists {
				return outbound.ErrLessonNotFound
			}
			return outbound.ErrLessonConflict
		}

		return reconcileLessonChildren(ctx, tx, l)
	})
}

// FindByID loads the lesson and its nested records from one snapshot.
func (r *LessonRepository) FindByID(ctx context.Context, id domainlesson.ID) (outbound.StoredLesson, error) {
	var stored outbound.StoredLesson

	err := r.readTx(ctx, func(tx pgx.Tx) error {
		row, err := scanLesson(tx.QueryRow(ctx, selectLessonSQL, id.String()))
		if errors.Is(err, pgx.ErrNoRows) {
			return outbound.ErrLessonNotFound
		}
		if err != nil {
			return fmt.Errorf("postgres: select lesson %q: %w", id.String(), err)
		}

		lesson, err := loadLessonAggregate(ctx, tx, row)
		if err != nil {
			return err
		}
		stored = outbound.StoredLesson{Lesson: lesson, Version: row.version, CourseID: row.courseID}
		return nil
	})
	if err != nil {
		return outbound.StoredLesson{}, err
	}
	return stored, nil
}

// ListByCourseChapter loads one page of lessons for a chapter inside one
// course and the total count from the same snapshot. Each item carries the
// stored aggregate version and its course ID.
func (r *LessonRepository) ListByCourseChapter(ctx context.Context, courseID string, chapterID domainlesson.ChapterID, filter outbound.LessonFilter) ([]outbound.StoredLesson, int, error) {
	if filter.Limit < 1 {
		return nil, 0, fmt.Errorf("postgres: list limit must be positive, got %d", filter.Limit)
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	items := make([]outbound.StoredLesson, 0, filter.Limit)
	total := 0

	err := r.readTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectLessonPageByCourseChapterSQL, courseID, chapterID.String(), filter.Limit, filter.Offset)
		if err != nil {
			return fmt.Errorf("postgres: select lesson page for course %q chapter %q: %w", courseID, chapterID.String(), err)
		}
		page := make([]lessonRow, 0, filter.Limit)
		for rows.Next() {
			row, err := scanLesson(rows)
			if err != nil {
				rows.Close()
				return fmt.Errorf("postgres: scan lesson row: %w", err)
			}
			page = append(page, row)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return fmt.Errorf("postgres: read lesson page: %w", err)
		}
		rows.Close()

		if err := tx.QueryRow(ctx, countLessonsByCourseChapterSQL, courseID, chapterID.String()).Scan(&total); err != nil {
			return fmt.Errorf("postgres: count lessons for course %q chapter %q: %w", courseID, chapterID.String(), err)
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

// ListByChapter loads one page of lessons for a chapter, ordered by position,
// and the total count from the same snapshot.
func (r *LessonRepository) ListByChapter(ctx context.Context, chapterID domainlesson.ChapterID, filter outbound.LessonFilter) ([]*domainlesson.Lesson, int, error) {
	if filter.Limit < 1 {
		return nil, 0, fmt.Errorf("postgres: list limit must be positive, got %d", filter.Limit)
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	items := make([]*domainlesson.Lesson, 0, filter.Limit)
	total := 0

	err := r.readTx(ctx, func(tx pgx.Tx) error {
		page, err := queryLessonPage(ctx, tx, chapterID.String(), filter)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, countLessonsByChapterSQL, chapterID.String()).Scan(&total); err != nil {
			return fmt.Errorf("postgres: count lessons for chapter %q: %w", chapterID.String(), err)
		}
		if len(page) == 0 {
			return nil
		}

		ids := make([]string, 0, len(page))
		for _, row := range page {
			ids = append(ids, row.id)
		}
		versionsByLesson, err := queryVersionsByLessonIDs(ctx, tx, ids)
		if err != nil {
			return err
		}
		objectivesByVersion, err := queryObjectivesByLessonIDs(ctx, tx, ids)
		if err != nil {
			return err
		}
		sectionsByVersion, err := querySectionsByLessonIDs(ctx, tx, ids)
		if err != nil {
			return err
		}
		blocksBySection, err := queryBlocksByLessonIDs(ctx, tx, ids)
		if err != nil {
			return err
		}

		for _, row := range page {
			lesson, err := buildLessonAggregate(row, versionsByLesson[row.id], objectivesByVersion, sectionsByVersion, blocksBySection)
			if err != nil {
				return err
			}
			items = append(items, lesson)
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *LessonRepository) writeTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("postgres: begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("postgres: commit transaction: %w", err)
	}
	return nil
}

func (r *LessonRepository) readTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return fmt.Errorf("postgres: begin read transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("postgres: commit read transaction: %w", err)
	}
	return nil
}

func currentPublishedVersionNumber(l *domainlesson.Lesson) *int {
	v, ok := l.CurrentPublishedVersion()
	if !ok {
		return nil
	}
	n := v.Number().Int()
	return &n
}

func nullableInt(v *int) any {
	if v == nil {
		return nil
	}
	return *v
}

func resolveCourseID(ctx context.Context, tx pgx.Tx, chapterID, lessonID string) (string, error) {
	rows, err := tx.Query(ctx, selectChapterCourseSQL, chapterID)
	if err != nil {
		return "", fmt.Errorf("postgres: resolve chapter %q course: %w", chapterID, err)
	}
	defer rows.Close()

	courseIDs := make([]string, 0, 1)
	for rows.Next() {
		var courseID string
		if err := rows.Scan(&courseID); err != nil {
			return "", fmt.Errorf("postgres: scan chapter %q course: %w", chapterID, err)
		}
		courseIDs = append(courseIDs, courseID)
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("postgres: read chapter %q course: %w", chapterID, err)
	}
	switch len(courseIDs) {
	case 0:
		return "", fmt.Errorf("postgres: chapter %q not found for lesson", chapterID)
	case 1:
		return courseIDs[0], nil
	default:
		if lessonID != "" {
			var existing string
			err := tx.QueryRow(ctx, selectLessonCourseIDSQL, lessonID).Scan(&existing)
			if err == nil {
				for _, id := range courseIDs {
					if id == existing {
						return existing, nil
					}
				}
			}
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return "", fmt.Errorf("postgres: resolve lesson %q course: %w", lessonID, err)
			}
		}
		return "", fmt.Errorf("postgres: chapter %q is ambiguous across courses; cannot resolve course_id", chapterID)
	}
}

type childKey struct {
	versionNumber int
	id            string
}

// queryChildKeys reads a (version_number, id) key column pair of one lesson.
func queryChildKeys(ctx context.Context, tx pgx.Tx, query, lessonID string) ([]childKey, error) {
	rows, err := tx.Query(ctx, query, lessonID)
	if err != nil {
		return nil, fmt.Errorf("postgres: read child keys of lesson %q: %w", lessonID, err)
	}
	defer rows.Close()

	keys := make([]childKey, 0)
	for rows.Next() {
		var key childKey
		if err := rows.Scan(&key.versionNumber, &key.id); err != nil {
			return nil, fmt.Errorf("postgres: scan child key of lesson %q: %w", lessonID, err)
		}
		keys = append(keys, key)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read child keys of lesson %q: %w", lessonID, err)
	}
	return keys, nil
}

// reconcileLessonChildren writes the child rows of a loaded lesson: kept rows
// keep their identity, new rows are inserted and rows no longer present in the
// aggregate are deleted. Other tables that reference lesson versions, sections
// or blocks therefore keep their foreign keys.
func reconcileLessonChildren(ctx context.Context, tx pgx.Tx, l *domainlesson.Lesson) error {
	lessonID := l.ID().String()

	wantedVersions := make(map[int]bool, len(l.Versions()))
	for _, v := range l.Versions() {
		wantedVersions[v.Number().Int()] = true
	}

	// Removed versions go first. Their objectives, sections and blocks are
	// removed by the ON DELETE CASCADE of the version foreign keys.
	rows, err := tx.Query(ctx, selectVersionNumbersSQL, lessonID)
	if err != nil {
		return fmt.Errorf("postgres: read versions of lesson %q: %w", lessonID, err)
	}
	storedVersions := make([]int, 0)
	for rows.Next() {
		var number int
		if err := rows.Scan(&number); err != nil {
			rows.Close()
			return fmt.Errorf("postgres: scan version of lesson %q: %w", lessonID, err)
		}
		storedVersions = append(storedVersions, number)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("postgres: read versions of lesson %q: %w", lessonID, err)
	}
	rows.Close()
	for _, number := range storedVersions {
		if wantedVersions[number] {
			continue
		}
		if _, err := tx.Exec(ctx, deleteVersionSQL, lessonID, number); err != nil {
			return fmt.Errorf("postgres: delete lesson %q version %d: %w", lessonID, number, err)
		}
	}
	for _, v := range l.Versions() {
		reason := ""
		if !v.RejectionReason().IsZero() {
			reason = v.RejectionReason().String()
		}
		if _, err := tx.Exec(ctx, upsertVersionSQL,
			lessonID,
			v.Number().Int(),
			v.Title().String(),
			v.Introduction().String(),
			string(v.Status()),
			reason,
			v.CreatedAt(),
			v.UpdatedAt(),
		); err != nil {
			return fmt.Errorf("postgres: upsert lesson %q version %d: %w", lessonID, v.Number().Int(), err)
		}
	}

	// Sections are written before blocks, because a block points at a section.
	// Removed sections are deleted after the blocks, so a block that moved to
	// another section is not removed by the cascade.
	if _, err := tx.Exec(ctx, offsetSectionPositionsSQL, lessonID, lessonPositionOffset); err != nil {
		return fmt.Errorf("postgres: move section positions of lesson %q: %w", lessonID, err)
	}
	wantedSections := make(map[childKey]bool)
	for _, v := range l.Versions() {
		for _, s := range v.Sections() {
			key := childKey{versionNumber: v.Number().Int(), id: s.ID().String()}
			wantedSections[key] = true
			if _, err := tx.Exec(ctx, upsertSectionSQL,
				lessonID,
				key.versionNumber,
				key.id,
				s.Title().String(),
				s.Position().Int(),
			); err != nil {
				return fmt.Errorf("postgres: upsert lesson %q version %d section %q: %w", lessonID, key.versionNumber, key.id, err)
			}
		}
	}

	if _, err := tx.Exec(ctx, offsetBlockPositionsSQL, lessonID, lessonPositionOffset); err != nil {
		return fmt.Errorf("postgres: move block positions of lesson %q: %w", lessonID, err)
	}
	wantedBlocks := make(map[childKey]bool)
	for _, v := range l.Versions() {
		for _, s := range v.Sections() {
			for _, b := range s.Blocks() {
				key := childKey{versionNumber: v.Number().Int(), id: b.ID().String()}
				wantedBlocks[key] = true
				m := b.Metadata()
				if _, err := tx.Exec(ctx, upsertBlockSQL,
					lessonID,
					key.versionNumber,
					s.ID().String(),
					key.id,
					string(b.Type()),
					b.Content().String(),
					b.Position().Int(),
					m.Language(),
					m.Caption(),
					m.AltText(),
					m.Format(),
				); err != nil {
					return fmt.Errorf("postgres: upsert lesson %q version %d block %q: %w", lessonID, key.versionNumber, key.id, err)
				}
			}
		}
	}

	storedBlocks, err := queryChildKeys(ctx, tx, selectBlockIDsSQL, lessonID)
	if err != nil {
		return err
	}
	for _, key := range storedBlocks {
		if wantedBlocks[key] {
			continue
		}
		if _, err := tx.Exec(ctx, deleteBlockSQL, lessonID, key.versionNumber, key.id); err != nil {
			return fmt.Errorf("postgres: delete lesson %q version %d block %q: %w", lessonID, key.versionNumber, key.id, err)
		}
	}

	storedSections, err := queryChildKeys(ctx, tx, selectSectionIDsSQL, lessonID)
	if err != nil {
		return err
	}
	for _, key := range storedSections {
		if wantedSections[key] {
			continue
		}
		if _, err := tx.Exec(ctx, deleteSectionSQL, lessonID, key.versionNumber, key.id); err != nil {
			return fmt.Errorf("postgres: delete lesson %q version %d section %q: %w", lessonID, key.versionNumber, key.id, err)
		}
	}

	if _, err := tx.Exec(ctx, offsetObjectivePositionsSQL, lessonID, lessonPositionOffset); err != nil {
		return fmt.Errorf("postgres: move objective positions of lesson %q: %w", lessonID, err)
	}
	wantedObjectives := make(map[childKey]bool)
	for _, v := range l.Versions() {
		for i, o := range v.Objectives() {
			key := childKey{versionNumber: v.Number().Int(), id: o.ID().String()}
			wantedObjectives[key] = true
			if _, err := tx.Exec(ctx, upsertObjectiveSQL,
				lessonID,
				key.versionNumber,
				key.id,
				o.Description().String(),
				string(o.Level()),
				i+1,
			); err != nil {
				return fmt.Errorf("postgres: upsert lesson %q version %d objective %q: %w", lessonID, key.versionNumber, key.id, err)
			}
		}
	}
	storedObjectives, err := queryChildKeys(ctx, tx, selectObjectiveIDsSQL, lessonID)
	if err != nil {
		return err
	}
	for _, key := range storedObjectives {
		if wantedObjectives[key] {
			continue
		}
		if _, err := tx.Exec(ctx, deleteObjectiveSQL, lessonID, key.versionNumber, key.id); err != nil {
			return fmt.Errorf("postgres: delete lesson %q version %d objective %q: %w", lessonID, key.versionNumber, key.id, err)
		}
	}

	return nil
}

func insertLessonAggregate(ctx context.Context, tx pgx.Tx, l *domainlesson.Lesson) error {
	lessonID := l.ID().String()
	for _, v := range l.Versions() {
		reason := ""
		if !v.RejectionReason().IsZero() {
			reason = v.RejectionReason().String()
		}
		if _, err := tx.Exec(ctx, insertVersionSQL,
			lessonID,
			v.Number().Int(),
			v.Title().String(),
			v.Introduction().String(),
			string(v.Status()),
			reason,
			v.CreatedAt(),
			v.UpdatedAt(),
		); err != nil {
			return fmt.Errorf("postgres: insert lesson %q version %d: %w", lessonID, v.Number().Int(), err)
		}

		for i, o := range v.Objectives() {
			if _, err := tx.Exec(ctx, insertObjectiveSQL,
				lessonID,
				v.Number().Int(),
				o.ID().String(),
				o.Description().String(),
				string(o.Level()),
				i+1,
			); err != nil {
				return fmt.Errorf("postgres: insert lesson %q version %d objective %q: %w", lessonID, v.Number().Int(), o.ID().String(), err)
			}
		}

		for _, s := range v.Sections() {
			if _, err := tx.Exec(ctx, insertSectionSQL,
				lessonID,
				v.Number().Int(),
				s.ID().String(),
				s.Title().String(),
				s.Position().Int(),
			); err != nil {
				return fmt.Errorf("postgres: insert lesson %q version %d section %q: %w", lessonID, v.Number().Int(), s.ID().String(), err)
			}
			for _, b := range s.Blocks() {
				m := b.Metadata()
				if _, err := tx.Exec(ctx, insertBlockSQL,
					lessonID,
					v.Number().Int(),
					s.ID().String(),
					b.ID().String(),
					string(b.Type()),
					b.Content().String(),
					b.Position().Int(),
					m.Language(),
					m.Caption(),
					m.AltText(),
					m.Format(),
				); err != nil {
					return fmt.Errorf("postgres: insert lesson %q version %d block %q: %w", lessonID, v.Number().Int(), b.ID().String(), err)
				}
			}
		}
	}
	return nil
}

type lessonRow struct {
	id                      string
	courseID                string
	chapterID               string
	position                int
	currentPublishedVersion *int
	version                 int64
	createdAt               time.Time
	updatedAt               time.Time
}

func scanLesson(row rowScanner) (lessonRow, error) {
	var r lessonRow
	err := row.Scan(&r.id, &r.courseID, &r.chapterID, &r.position, &r.currentPublishedVersion, &r.version, &r.createdAt, &r.updatedAt)
	return r, err
}

type versionRow struct {
	lessonID        string
	versionNumber   int
	title           string
	introduction    string
	status          string
	rejectionReason string
	createdAt       time.Time
	updatedAt       time.Time
}

type objectiveRow struct {
	lessonID      string
	versionNumber int
	id            string
	description   string
	level         string
	position      int
}

type sectionRow struct {
	lessonID      string
	versionNumber int
	id            string
	title         string
	position      int
}

type blockRow struct {
	lessonID      string
	versionNumber int
	sectionID     string
	id            string
	blockType     string
	content       string
	position      int
	language      string
	caption       string
	altText       string
	format        string
}

func queryLessonPage(ctx context.Context, tx pgx.Tx, chapterID string, filter outbound.LessonFilter) ([]lessonRow, error) {
	rows, err := tx.Query(ctx, selectLessonPageByChapterSQL, chapterID, filter.Limit, filter.Offset)
	if err != nil {
		return nil, fmt.Errorf("postgres: select lesson page for chapter %q: %w", chapterID, err)
	}
	defer rows.Close()

	page := make([]lessonRow, 0, filter.Limit)
	for rows.Next() {
		row, err := scanLesson(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan lesson row: %w", err)
		}
		page = append(page, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read lesson page: %w", err)
	}
	return page, nil
}

func loadLessonAggregate(ctx context.Context, tx pgx.Tx, row lessonRow) (*domainlesson.Lesson, error) {
	versions, err := queryVersions(ctx, tx, row.id)
	if err != nil {
		return nil, err
	}
	objectives, err := queryObjectives(ctx, tx, row.id)
	if err != nil {
		return nil, err
	}
	sections, err := querySections(ctx, tx, row.id)
	if err != nil {
		return nil, err
	}
	blocks, err := queryBlocks(ctx, tx, row.id)
	if err != nil {
		return nil, err
	}
	return buildLessonAggregate(row, versions, groupObjectivesByVersion(objectives), groupSectionsByVersion(sections), groupBlocksBySection(blocks))
}

func queryVersions(ctx context.Context, tx pgx.Tx, lessonID string) ([]versionRow, error) {
	rows, err := tx.Query(ctx, selectVersionsSQL, lessonID)
	if err != nil {
		return nil, fmt.Errorf("postgres: select versions of lesson %q: %w", lessonID, err)
	}
	defer rows.Close()
	out := make([]versionRow, 0)
	for rows.Next() {
		var r versionRow
		r.lessonID = lessonID
		if err := rows.Scan(&r.versionNumber, &r.title, &r.introduction, &r.status, &r.rejectionReason, &r.createdAt, &r.updatedAt); err != nil {
			return nil, fmt.Errorf("postgres: scan version of lesson %q: %w", lessonID, err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read versions of lesson %q: %w", lessonID, err)
	}
	return out, nil
}

func queryObjectives(ctx context.Context, tx pgx.Tx, lessonID string) ([]objectiveRow, error) {
	rows, err := tx.Query(ctx, selectObjectivesSQL, lessonID)
	if err != nil {
		return nil, fmt.Errorf("postgres: select objectives of lesson %q: %w", lessonID, err)
	}
	defer rows.Close()
	out := make([]objectiveRow, 0)
	for rows.Next() {
		var r objectiveRow
		r.lessonID = lessonID
		if err := rows.Scan(&r.versionNumber, &r.id, &r.description, &r.level, &r.position); err != nil {
			return nil, fmt.Errorf("postgres: scan objective of lesson %q: %w", lessonID, err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read objectives of lesson %q: %w", lessonID, err)
	}
	return out, nil
}

func querySections(ctx context.Context, tx pgx.Tx, lessonID string) ([]sectionRow, error) {
	rows, err := tx.Query(ctx, selectSectionsSQL, lessonID)
	if err != nil {
		return nil, fmt.Errorf("postgres: select sections of lesson %q: %w", lessonID, err)
	}
	defer rows.Close()
	out := make([]sectionRow, 0)
	for rows.Next() {
		var r sectionRow
		r.lessonID = lessonID
		if err := rows.Scan(&r.versionNumber, &r.id, &r.title, &r.position); err != nil {
			return nil, fmt.Errorf("postgres: scan section of lesson %q: %w", lessonID, err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read sections of lesson %q: %w", lessonID, err)
	}
	return out, nil
}

func queryBlocks(ctx context.Context, tx pgx.Tx, lessonID string) ([]blockRow, error) {
	rows, err := tx.Query(ctx, selectBlocksSQL, lessonID)
	if err != nil {
		return nil, fmt.Errorf("postgres: select content blocks of lesson %q: %w", lessonID, err)
	}
	defer rows.Close()
	out := make([]blockRow, 0)
	for rows.Next() {
		var r blockRow
		r.lessonID = lessonID
		if err := rows.Scan(&r.versionNumber, &r.sectionID, &r.id, &r.blockType, &r.content, &r.position, &r.language, &r.caption, &r.altText, &r.format); err != nil {
			return nil, fmt.Errorf("postgres: scan content block of lesson %q: %w", lessonID, err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read content blocks of lesson %q: %w", lessonID, err)
	}
	return out, nil
}

func queryVersionsByLessonIDs(ctx context.Context, tx pgx.Tx, lessonIDs []string) (map[string][]versionRow, error) {
	out := make(map[string][]versionRow, len(lessonIDs))
	rows, err := tx.Query(ctx, selectVersionsByLessonIDsSQL, lessonIDs)
	if err != nil {
		return nil, fmt.Errorf("postgres: select versions for %d lessons: %w", len(lessonIDs), err)
	}
	defer rows.Close()
	for rows.Next() {
		var r versionRow
		if err := rows.Scan(&r.lessonID, &r.versionNumber, &r.title, &r.introduction, &r.status, &r.rejectionReason, &r.createdAt, &r.updatedAt); err != nil {
			return nil, fmt.Errorf("postgres: scan version row: %w", err)
		}
		out[r.lessonID] = append(out[r.lessonID], r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read version rows: %w", err)
	}
	return out, nil
}

func queryObjectivesByLessonIDs(ctx context.Context, tx pgx.Tx, lessonIDs []string) (map[string]map[int][]objectiveRow, error) {
	rows, err := tx.Query(ctx, selectObjectivesByLessonIDsSQL, lessonIDs)
	if err != nil {
		return nil, fmt.Errorf("postgres: select objectives for %d lessons: %w", len(lessonIDs), err)
	}
	defer rows.Close()
	out := make(map[string]map[int][]objectiveRow, len(lessonIDs))
	for rows.Next() {
		var r objectiveRow
		if err := rows.Scan(&r.lessonID, &r.versionNumber, &r.id, &r.description, &r.level, &r.position); err != nil {
			return nil, fmt.Errorf("postgres: scan objective row: %w", err)
		}
		if out[r.lessonID] == nil {
			out[r.lessonID] = map[int][]objectiveRow{}
		}
		out[r.lessonID][r.versionNumber] = append(out[r.lessonID][r.versionNumber], r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read objective rows: %w", err)
	}
	return out, nil
}

func querySectionsByLessonIDs(ctx context.Context, tx pgx.Tx, lessonIDs []string) (map[string]map[int][]sectionRow, error) {
	rows, err := tx.Query(ctx, selectSectionsByLessonIDsSQL, lessonIDs)
	if err != nil {
		return nil, fmt.Errorf("postgres: select sections for %d lessons: %w", len(lessonIDs), err)
	}
	defer rows.Close()
	out := make(map[string]map[int][]sectionRow, len(lessonIDs))
	for rows.Next() {
		var r sectionRow
		if err := rows.Scan(&r.lessonID, &r.versionNumber, &r.id, &r.title, &r.position); err != nil {
			return nil, fmt.Errorf("postgres: scan section row: %w", err)
		}
		if out[r.lessonID] == nil {
			out[r.lessonID] = map[int][]sectionRow{}
		}
		out[r.lessonID][r.versionNumber] = append(out[r.lessonID][r.versionNumber], r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read section rows: %w", err)
	}
	return out, nil
}

func queryBlocksByLessonIDs(ctx context.Context, tx pgx.Tx, lessonIDs []string) (map[string]map[int]map[string][]blockRow, error) {
	rows, err := tx.Query(ctx, selectBlocksByLessonIDsSQL, lessonIDs)
	if err != nil {
		return nil, fmt.Errorf("postgres: select content blocks for %d lessons: %w", len(lessonIDs), err)
	}
	defer rows.Close()
	out := make(map[string]map[int]map[string][]blockRow, len(lessonIDs))
	for rows.Next() {
		var r blockRow
		if err := rows.Scan(&r.lessonID, &r.versionNumber, &r.sectionID, &r.id, &r.blockType, &r.content, &r.position, &r.language, &r.caption, &r.altText, &r.format); err != nil {
			return nil, fmt.Errorf("postgres: scan content block row: %w", err)
		}
		if out[r.lessonID] == nil {
			out[r.lessonID] = map[int]map[string][]blockRow{}
		}
		if out[r.lessonID][r.versionNumber] == nil {
			out[r.lessonID][r.versionNumber] = map[string][]blockRow{}
		}
		out[r.lessonID][r.versionNumber][r.sectionID] = append(out[r.lessonID][r.versionNumber][r.sectionID], r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read content block rows: %w", err)
	}
	return out, nil
}

func groupObjectivesByVersion(rows []objectiveRow) map[string]map[int][]objectiveRow {
	out := make(map[string]map[int][]objectiveRow)
	for _, r := range rows {
		if out[r.lessonID] == nil {
			out[r.lessonID] = map[int][]objectiveRow{}
		}
		out[r.lessonID][r.versionNumber] = append(out[r.lessonID][r.versionNumber], r)
	}
	return out
}

func groupSectionsByVersion(rows []sectionRow) map[string]map[int][]sectionRow {
	out := make(map[string]map[int][]sectionRow)
	for _, r := range rows {
		if out[r.lessonID] == nil {
			out[r.lessonID] = map[int][]sectionRow{}
		}
		out[r.lessonID][r.versionNumber] = append(out[r.lessonID][r.versionNumber], r)
	}
	return out
}

func groupBlocksBySection(rows []blockRow) map[string]map[int]map[string][]blockRow {
	out := make(map[string]map[int]map[string][]blockRow)
	for _, r := range rows {
		if out[r.lessonID] == nil {
			out[r.lessonID] = map[int]map[string][]blockRow{}
		}
		if out[r.lessonID][r.versionNumber] == nil {
			out[r.lessonID][r.versionNumber] = map[string][]blockRow{}
		}
		out[r.lessonID][r.versionNumber][r.sectionID] = append(out[r.lessonID][r.versionNumber][r.sectionID], r)
	}
	return out
}

func buildLessonAggregate(
	row lessonRow,
	versionRows []versionRow,
	objectivesByLesson map[string]map[int][]objectiveRow,
	sectionsByLesson map[string]map[int][]sectionRow,
	blocksByLesson map[string]map[int]map[string][]blockRow,
) (*domainlesson.Lesson, error) {
	id, err := domainlesson.NewID(row.id)
	if err != nil {
		return nil, fmt.Errorf("postgres: lesson %q: %w", row.id, err)
	}
	chapterID, err := domainlesson.NewChapterID(row.chapterID)
	if err != nil {
		return nil, fmt.Errorf("postgres: lesson %q: %w", row.id, err)
	}
	position, err := domainlesson.NewPosition(row.position)
	if err != nil {
		return nil, fmt.Errorf("postgres: lesson %q: %w", row.id, err)
	}

	versions := make([]domainlesson.LessonVersion, 0, len(versionRows))
	for _, vr := range versionRows {
		objectives := objectivesByLesson[row.id][vr.versionNumber]
		sections := sectionsByLesson[row.id][vr.versionNumber]
		blocksBySection := map[string][]blockRow{}
		if blocksByLesson[row.id] != nil {
			blocksBySection = blocksByLesson[row.id][vr.versionNumber]
		}
		v, err := buildLessonVersion(row.id, vr, objectives, sections, blocksBySection)
		if err != nil {
			return nil, err
		}
		versions = append(versions, v)
	}

	var published *domainlesson.VersionNumber
	if row.currentPublishedVersion != nil {
		n, err := domainlesson.NewVersionNumber(*row.currentPublishedVersion)
		if err != nil {
			return nil, fmt.Errorf("postgres: lesson %q: %w", row.id, err)
		}
		published = &n
	}

	lesson, err := domainlesson.Restore(id, chapterID, position, versions, published, row.createdAt, row.updatedAt)
	if err != nil {
		return nil, fmt.Errorf("postgres: lesson %q: %w", row.id, err)
	}
	return lesson, nil
}

func buildLessonVersion(lessonID string, row versionRow, objectives []objectiveRow, sections []sectionRow, blocksBySection map[string][]blockRow) (domainlesson.LessonVersion, error) {
	number, err := domainlesson.NewVersionNumber(row.versionNumber)
	if err != nil {
		return domainlesson.LessonVersion{}, fmt.Errorf("postgres: lesson %q version %d: %w", lessonID, row.versionNumber, err)
	}
	title, err := domainlesson.NewVersionTitle(row.title)
	if err != nil {
		return domainlesson.LessonVersion{}, fmt.Errorf("postgres: lesson %q version %d: %w", lessonID, row.versionNumber, err)
	}
	intro, err := domainlesson.NewIntroduction(row.introduction)
	if err != nil {
		return domainlesson.LessonVersion{}, fmt.Errorf("postgres: lesson %q version %d: %w", lessonID, row.versionNumber, err)
	}

	domainObjectives := make([]domainlesson.LearningObjective, 0, len(objectives))
	for _, o := range objectives {
		objID, err := domainlesson.NewObjectiveID(o.id)
		if err != nil {
			return domainlesson.LessonVersion{}, fmt.Errorf("postgres: lesson %q version %d objective %q: %w", lessonID, row.versionNumber, o.id, err)
		}
		desc, err := domainlesson.NewObjectiveDescription(o.description)
		if err != nil {
			return domainlesson.LessonVersion{}, fmt.Errorf("postgres: lesson %q version %d objective %q: %w", lessonID, row.versionNumber, o.id, err)
		}
		obj, err := domainlesson.RestoreLearningObjective(objID, desc, domainlesson.CognitiveLevel(o.level))
		if err != nil {
			return domainlesson.LessonVersion{}, fmt.Errorf("postgres: lesson %q version %d objective %q: %w", lessonID, row.versionNumber, o.id, err)
		}
		domainObjectives = append(domainObjectives, obj)
	}

	domainSections := make([]domainlesson.Section, 0, len(sections))
	for _, s := range sections {
		sectionID, err := domainlesson.NewSectionID(s.id)
		if err != nil {
			return domainlesson.LessonVersion{}, fmt.Errorf("postgres: lesson %q version %d section %q: %w", lessonID, row.versionNumber, s.id, err)
		}
		sectionTitle, err := domainlesson.NewSectionTitle(s.title)
		if err != nil {
			return domainlesson.LessonVersion{}, fmt.Errorf("postgres: lesson %q version %d section %q: %w", lessonID, row.versionNumber, s.id, err)
		}
		sectionPos, err := domainlesson.NewSectionPosition(s.position)
		if err != nil {
			return domainlesson.LessonVersion{}, fmt.Errorf("postgres: lesson %q version %d section %q: %w", lessonID, row.versionNumber, s.id, err)
		}
		blockRows := blocksBySection[s.id]
		domainBlocks := make([]domainlesson.ContentBlock, 0, len(blockRows))
		for _, b := range blockRows {
			blockID, err := domainlesson.NewBlockID(b.id)
			if err != nil {
				return domainlesson.LessonVersion{}, fmt.Errorf("postgres: lesson %q version %d block %q: %w", lessonID, row.versionNumber, b.id, err)
			}
			content, err := domainlesson.NewBlockContent(b.content)
			if err != nil {
				return domainlesson.LessonVersion{}, fmt.Errorf("postgres: lesson %q version %d block %q: %w", lessonID, row.versionNumber, b.id, err)
			}
			blockPos, err := domainlesson.NewBlockPosition(b.position)
			if err != nil {
				return domainlesson.LessonVersion{}, fmt.Errorf("postgres: lesson %q version %d block %q: %w", lessonID, row.versionNumber, b.id, err)
			}
			metadata := domainlesson.NewBlockMetadata(b.language, b.caption, b.altText, b.format)
			block, err := domainlesson.RestoreContentBlock(blockID, domainlesson.BlockType(b.blockType), content, metadata, blockPos)
			if err != nil {
				return domainlesson.LessonVersion{}, fmt.Errorf("postgres: lesson %q version %d block %q: %w", lessonID, row.versionNumber, b.id, err)
			}
			domainBlocks = append(domainBlocks, block)
		}
		section, err := domainlesson.RestoreSection(sectionID, sectionTitle, sectionPos, domainBlocks)
		if err != nil {
			return domainlesson.LessonVersion{}, fmt.Errorf("postgres: lesson %q version %d section %q: %w", lessonID, row.versionNumber, s.id, err)
		}
		domainSections = append(domainSections, section)
	}

	var reason domainlesson.RejectionReason
	if row.rejectionReason != "" {
		reason, err = domainlesson.NewRejectionReason(row.rejectionReason)
		if err != nil {
			return domainlesson.LessonVersion{}, fmt.Errorf("postgres: lesson %q version %d: %w", lessonID, row.versionNumber, err)
		}
	}

	v, err := domainlesson.RestoreLessonVersion(number, title, intro, domainObjectives, domainSections, domainlesson.VersionStatus(row.status), reason, row.createdAt, row.updatedAt)
	if err != nil {
		return domainlesson.LessonVersion{}, fmt.Errorf("postgres: lesson %q version %d: %w", lessonID, row.versionNumber, err)
	}
	return v, nil
}
