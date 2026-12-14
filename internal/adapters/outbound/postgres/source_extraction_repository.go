package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	domainsourceextraction "github.com/seplatform/backend/internal/domain/sourceextraction"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// SourceExtractionRepository is the PostgreSQL implementation of
// outbound.SourceExtractionRepository.
type SourceExtractionRepository struct {
	db DB
}

var _ outbound.SourceExtractionRepository = (*SourceExtractionRepository)(nil)

// NewSourceExtractionRepository builds the adapter around a database handle.
func NewSourceExtractionRepository(db DB) *SourceExtractionRepository {
	return &SourceExtractionRepository{db: db}
}

const insertSourceExtractionSQL = `
INSERT INTO source_extractions (
    id, source_id, asset_id, asset_checksum, extraction_number, status,
    parser_name, parser_version, artifact_ref, failure_reason,
    started_at, finished_at, version, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, 1, $13, $14)`

const updateSourceExtractionSQL = `
UPDATE source_extractions
   SET status = $2,
       parser_name = $3,
       parser_version = $4,
       artifact_ref = $5,
       failure_reason = $6,
       started_at = $7,
       finished_at = $8,
       updated_at = $9,
       version = version + 1
 WHERE id = $1 AND version = $10`

const sourceExtractionExistsSQL = `SELECT EXISTS (SELECT 1 FROM source_extractions WHERE id = $1)`

const selectSourceExtractionSQL = `
SELECT id, source_id, asset_id, asset_checksum, extraction_number, status,
       parser_name, parser_version, artifact_ref, failure_reason,
       started_at, finished_at, version, created_at, updated_at
  FROM source_extractions
 WHERE id = $1`

const selectSourceExtractionPageSQL = `
SELECT id, source_id, asset_id, asset_checksum, extraction_number, status,
       parser_name, parser_version, artifact_ref, failure_reason,
       started_at, finished_at, version, created_at, updated_at
  FROM source_extractions
 WHERE source_id = $1
 ORDER BY extraction_number DESC, id
 LIMIT $2 OFFSET $3`

const countSourceExtractionsSQL = `SELECT count(*) FROM source_extractions WHERE source_id = $1`

const nextSourceExtractionNumberSQL = `
SELECT COALESCE(MAX(extraction_number), 0) + 1
  FROM source_extractions
 WHERE source_id = $1`

const deleteSourceExtractionSegmentsSQL = `DELETE FROM source_extraction_segments WHERE extraction_id = $1`

const insertSourceExtractionSegmentSQL = `
INSERT INTO source_extraction_segments (
    extraction_id, id, parent_id, kind, label,
    page_start, page_end, slide_start, slide_end,
    chapter_label, section_label, paragraph_start, paragraph_end,
    char_start, char_end, order_index, text_hash, preview
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)`

const selectSourceExtractionSegmentsSQL = `
SELECT id, parent_id, kind, label, page_start, page_end, slide_start, slide_end,
       chapter_label, section_label, paragraph_start, paragraph_end,
       char_start, char_end, order_index, text_hash, preview
  FROM source_extraction_segments
 WHERE extraction_id = $1
 ORDER BY order_index`

const selectSourceExtractionSegmentsByExtractionIDsSQL = `
SELECT extraction_id, id, parent_id, kind, label, page_start, page_end, slide_start, slide_end,
       chapter_label, section_label, paragraph_start, paragraph_end,
       char_start, char_end, order_index, text_hash, preview
  FROM source_extraction_segments
 WHERE extraction_id = ANY($1)
 ORDER BY extraction_id, order_index`

// Create inserts the extraction and its segments in one transaction.
func (r *SourceExtractionRepository) Create(ctx context.Context, extraction *domainsourceextraction.Extraction) error {
	if extraction == nil {
		return errors.New("postgres: create needs a source extraction")
	}
	return r.writeTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insertSourceExtractionSQL,
			extraction.ID().String(),
			extraction.SourceID().String(),
			extraction.AssetID().String(),
			extraction.AssetChecksum(),
			extraction.Number(),
			string(extraction.Status()),
			extraction.ParserName(),
			extraction.ParserVersion(),
			extraction.ArtifactRef(),
			extraction.FailureReason(),
			nullableTime(extraction.StartedAt()),
			nullableTime(extraction.FinishedAt()),
			extraction.CreatedAt(),
			extraction.UpdatedAt(),
		)
		if err != nil {
			return fmt.Errorf("postgres: insert source extraction %q: %w", extraction.ID().String(), err)
		}
		return insertSourceExtractionSegments(ctx, tx, extraction)
	})
}

// Update replaces the extraction and its segments in one transaction, but only
// while the stored version matches stored.Version.
func (r *SourceExtractionRepository) Update(ctx context.Context, stored outbound.StoredSourceExtraction) error {
	if stored.Extraction == nil {
		return errors.New("postgres: update needs a source extraction")
	}
	if stored.Version < 1 {
		return fmt.Errorf("postgres: update needs a loaded version, got %d", stored.Version)
	}
	extraction := stored.Extraction
	id := extraction.ID().String()

	return r.writeTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, updateSourceExtractionSQL,
			id,
			string(extraction.Status()),
			extraction.ParserName(),
			extraction.ParserVersion(),
			extraction.ArtifactRef(),
			extraction.FailureReason(),
			nullableTime(extraction.StartedAt()),
			nullableTime(extraction.FinishedAt()),
			extraction.UpdatedAt(),
			stored.Version,
		)
		if err != nil {
			return fmt.Errorf("postgres: update source extraction %q: %w", id, err)
		}
		if tag.RowsAffected() == 0 {
			var exists bool
			if err := tx.QueryRow(ctx, sourceExtractionExistsSQL, id).Scan(&exists); err != nil {
				return fmt.Errorf("postgres: check source extraction %q: %w", id, err)
			}
			if !exists {
				return outbound.ErrSourceExtractionNotFound
			}
			return outbound.ErrSourceExtractionConflict
		}
		if _, err := tx.Exec(ctx, deleteSourceExtractionSegmentsSQL, id); err != nil {
			return fmt.Errorf("postgres: delete segments of extraction %q: %w", id, err)
		}
		return insertSourceExtractionSegments(ctx, tx, extraction)
	})
}

// FindByID loads one extraction and its segments from a snapshot.
func (r *SourceExtractionRepository) FindByID(ctx context.Context, id domainsourceextraction.ID) (outbound.StoredSourceExtraction, error) {
	var stored outbound.StoredSourceExtraction
	err := r.readTx(ctx, func(tx pgx.Tx) error {
		row, err := scanSourceExtraction(tx.QueryRow(ctx, selectSourceExtractionSQL, id.String()))
		if errors.Is(err, pgx.ErrNoRows) {
			return outbound.ErrSourceExtractionNotFound
		}
		if err != nil {
			return fmt.Errorf("postgres: select source extraction %q: %w", id.String(), err)
		}
		segments, err := querySourceExtractionSegments(ctx, tx, id.String())
		if err != nil {
			return err
		}
		extraction, err := buildSourceExtraction(row, segments)
		if err != nil {
			return err
		}
		stored = outbound.StoredSourceExtraction{Extraction: extraction, Version: row.version}
		return nil
	})
	if err != nil {
		return outbound.StoredSourceExtraction{}, err
	}
	return stored, nil
}

// ListBySource loads one page of extractions and the total count.
func (r *SourceExtractionRepository) ListBySource(ctx context.Context, sourceID domainsourceextraction.SourceID, filter outbound.SourceExtractionFilter) ([]*domainsourceextraction.Extraction, int, error) {
	if filter.Limit < 1 {
		return nil, 0, fmt.Errorf("postgres: list limit must be positive, got %d", filter.Limit)
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	items := make([]*domainsourceextraction.Extraction, 0, filter.Limit)
	total := 0
	err := r.readTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectSourceExtractionPageSQL, sourceID.String(), filter.Limit, filter.Offset)
		if err != nil {
			return fmt.Errorf("postgres: select extraction page: %w", err)
		}
		page := make([]sourceExtractionRow, 0, filter.Limit)
		for rows.Next() {
			row, err := scanSourceExtraction(rows)
			if err != nil {
				rows.Close()
				return fmt.Errorf("postgres: scan extraction row: %w", err)
			}
			page = append(page, row)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return fmt.Errorf("postgres: read extraction page: %w", err)
		}
		rows.Close()

		if err := tx.QueryRow(ctx, countSourceExtractionsSQL, sourceID.String()).Scan(&total); err != nil {
			return fmt.Errorf("postgres: count extractions of source %q: %w", sourceID.String(), err)
		}
		if len(page) == 0 {
			return nil
		}
		ids := make([]string, 0, len(page))
		for _, row := range page {
			ids = append(ids, row.id)
		}
		segmentsByExtraction, err := querySourceExtractionSegmentsByExtractionIDs(ctx, tx, ids)
		if err != nil {
			return err
		}
		for _, row := range page {
			extraction, err := buildSourceExtraction(row, segmentsByExtraction[row.id])
			if err != nil {
				return err
			}
			items = append(items, extraction)
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// NextNumber returns the next extraction number for a source.
func (r *SourceExtractionRepository) NextNumber(ctx context.Context, sourceID domainsourceextraction.SourceID) (int, error) {
	var number int
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("postgres: begin next number: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := tx.QueryRow(ctx, nextSourceExtractionNumberSQL, sourceID.String()).Scan(&number); err != nil {
		return 0, fmt.Errorf("postgres: next extraction number for source %q: %w", sourceID.String(), err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("postgres: commit next number: %w", err)
	}
	return number, nil
}

func (r *SourceExtractionRepository) writeTx(ctx context.Context, fn func(pgx.Tx) error) error {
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

func (r *SourceExtractionRepository) readTx(ctx context.Context, fn func(pgx.Tx) error) error {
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

func nullableTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

func insertSourceExtractionSegments(ctx context.Context, tx pgx.Tx, extraction *domainsourceextraction.Extraction) error {
	for _, s := range extraction.Segments() {
		if _, err := tx.Exec(ctx, insertSourceExtractionSegmentSQL,
			extraction.ID().String(),
			s.ID(),
			s.ParentID(),
			string(s.Kind()),
			s.Label(),
			s.PageStart(),
			s.PageEnd(),
			s.SlideStart(),
			s.SlideEnd(),
			s.ChapterLabel(),
			s.SectionLabel(),
			s.ParagraphStart(),
			s.ParagraphEnd(),
			s.CharStart(),
			s.CharEnd(),
			s.Order(),
			s.TextHash(),
			s.Preview(),
		); err != nil {
			return fmt.Errorf("postgres: insert extraction %q segment %q: %w", extraction.ID().String(), s.ID(), err)
		}
	}
	return nil
}

type sourceExtractionRow struct {
	id            string
	sourceID      string
	assetID       string
	assetChecksum string
	number        int
	status        string
	parserName    string
	parserVersion string
	artifactRef   string
	failureReason string
	startedAt     *time.Time
	finishedAt    *time.Time
	version       int64
	createdAt     time.Time
	updatedAt     time.Time
}

type sourceSegmentRow struct {
	extractionID   string
	id             string
	parentID       string
	kind           string
	label          string
	pageStart      int
	pageEnd        int
	slideStart     int
	slideEnd       int
	chapterLabel   string
	sectionLabel   string
	paragraphStart int
	paragraphEnd   int
	charStart      int
	charEnd        int
	order          int
	textHash       string
	preview        string
}

func scanSourceExtraction(row rowScanner) (sourceExtractionRow, error) {
	var r sourceExtractionRow
	err := row.Scan(
		&r.id, &r.sourceID, &r.assetID, &r.assetChecksum, &r.number, &r.status,
		&r.parserName, &r.parserVersion, &r.artifactRef, &r.failureReason,
		&r.startedAt, &r.finishedAt, &r.version, &r.createdAt, &r.updatedAt,
	)
	return r, err
}

func querySourceExtractionSegments(ctx context.Context, tx pgx.Tx, extractionID string) ([]sourceSegmentRow, error) {
	rows, err := tx.Query(ctx, selectSourceExtractionSegmentsSQL, extractionID)
	if err != nil {
		return nil, fmt.Errorf("postgres: select segments of extraction %q: %w", extractionID, err)
	}
	defer rows.Close()
	out := make([]sourceSegmentRow, 0)
	for rows.Next() {
		var r sourceSegmentRow
		r.extractionID = extractionID
		if err := rows.Scan(
			&r.id, &r.parentID, &r.kind, &r.label, &r.pageStart, &r.pageEnd,
			&r.slideStart, &r.slideEnd, &r.chapterLabel, &r.sectionLabel,
			&r.paragraphStart, &r.paragraphEnd, &r.charStart, &r.charEnd,
			&r.order, &r.textHash, &r.preview,
		); err != nil {
			return nil, fmt.Errorf("postgres: scan segment of extraction %q: %w", extractionID, err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read segments of extraction %q: %w", extractionID, err)
	}
	return out, nil
}

func querySourceExtractionSegmentsByExtractionIDs(ctx context.Context, tx pgx.Tx, extractionIDs []string) (map[string][]sourceSegmentRow, error) {
	rows, err := tx.Query(ctx, selectSourceExtractionSegmentsByExtractionIDsSQL, extractionIDs)
	if err != nil {
		return nil, fmt.Errorf("postgres: select segments for %d extractions: %w", len(extractionIDs), err)
	}
	defer rows.Close()
	out := make(map[string][]sourceSegmentRow, len(extractionIDs))
	for rows.Next() {
		var r sourceSegmentRow
		if err := rows.Scan(
			&r.extractionID, &r.id, &r.parentID, &r.kind, &r.label, &r.pageStart, &r.pageEnd,
			&r.slideStart, &r.slideEnd, &r.chapterLabel, &r.sectionLabel,
			&r.paragraphStart, &r.paragraphEnd, &r.charStart, &r.charEnd,
			&r.order, &r.textHash, &r.preview,
		); err != nil {
			return nil, fmt.Errorf("postgres: scan extraction segment row: %w", err)
		}
		out[r.extractionID] = append(out[r.extractionID], r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read extraction segment rows: %w", err)
	}
	return out, nil
}

func buildSourceExtraction(row sourceExtractionRow, segments []sourceSegmentRow) (*domainsourceextraction.Extraction, error) {
	id, err := domainsourceextraction.NewID(row.id)
	if err != nil {
		return nil, fmt.Errorf("postgres: extraction %q: %w", row.id, err)
	}
	sourceID, err := domainsourceextraction.NewSourceID(row.sourceID)
	if err != nil {
		return nil, fmt.Errorf("postgres: extraction %q: %w", row.id, err)
	}
	assetID, err := domainsourceextraction.NewAssetID(row.assetID)
	if err != nil {
		return nil, fmt.Errorf("postgres: extraction %q: %w", row.id, err)
	}

	domainSegments := make([]domainsourceextraction.Segment, 0, len(segments))
	for _, s := range segments {
		segment, err := domainsourceextraction.RestoreSegment(domainsourceextraction.SegmentInput{
			ID:             s.id,
			ParentID:       s.parentID,
			Kind:           domainsourceextraction.SegmentKind(s.kind),
			Label:          s.label,
			PageStart:      s.pageStart,
			PageEnd:        s.pageEnd,
			SlideStart:     s.slideStart,
			SlideEnd:       s.slideEnd,
			ChapterLabel:   s.chapterLabel,
			SectionLabel:   s.sectionLabel,
			ParagraphStart: s.paragraphStart,
			ParagraphEnd:   s.paragraphEnd,
			CharStart:      s.charStart,
			CharEnd:        s.charEnd,
			Order:          s.order,
			TextHash:       s.textHash,
			Preview:        s.preview,
		})
		if err != nil {
			return nil, fmt.Errorf("postgres: extraction %q segment %q: %w", row.id, s.id, err)
		}
		domainSegments = append(domainSegments, segment)
	}

	startedAt := time.Time{}
	if row.startedAt != nil {
		startedAt = *row.startedAt
	}
	finishedAt := time.Time{}
	if row.finishedAt != nil {
		finishedAt = *row.finishedAt
	}

	extraction, err := domainsourceextraction.RestoreExtraction(
		id, sourceID, assetID, row.assetChecksum, row.number,
		domainsourceextraction.Status(row.status), row.parserName, row.parserVersion,
		row.artifactRef, row.failureReason, domainSegments,
		startedAt, finishedAt, row.createdAt, row.updatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("postgres: extraction %q: %w", row.id, err)
	}
	return extraction, nil
}
