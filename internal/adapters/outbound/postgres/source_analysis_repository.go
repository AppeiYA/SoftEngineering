package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/seplatform/backend/internal/domain/sourceanalysis"
	"github.com/seplatform/backend/internal/domain/sourceextraction"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// SourceAnalysisRepository is the PostgreSQL implementation of
// outbound.SourceAnalysisRepository.
type SourceAnalysisRepository struct {
	db DB
}

var _ outbound.SourceAnalysisRepository = (*SourceAnalysisRepository)(nil)

// NewSourceAnalysisRepository builds the adapter around a database handle.
func NewSourceAnalysisRepository(db DB) *SourceAnalysisRepository {
	return &SourceAnalysisRepository{db: db}
}

const insertSourceAnalysisSQL = `
INSERT INTO source_analyses (
    id, owner_id, status, input_fingerprint, prompt_id, prompt_version,
    provider, model, failure_reason, started_at, finished_at, version,
    created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, 1, $12, $13)`

const updateSourceAnalysisSQL = `
UPDATE source_analyses
   SET status = $2,
       provider = $3,
       model = $4,
       failure_reason = $5,
       started_at = $6,
       finished_at = $7,
       updated_at = $8,
       version = version + 1
 WHERE id = $1 AND version = $9`

const sourceAnalysisExistsSQL = `SELECT EXISTS (SELECT 1 FROM source_analyses WHERE id = $1)`

const selectSourceAnalysisSQL = `
SELECT id, owner_id, status, input_fingerprint, prompt_id, prompt_version,
       provider, model, failure_reason, started_at, finished_at, version,
       created_at, updated_at
  FROM source_analyses
 WHERE id = $1`

const selectSourceAnalysisPageSQL = `
SELECT DISTINCT a.id, a.owner_id, a.status, a.input_fingerprint, a.prompt_id, a.prompt_version,
       a.provider, a.model, a.failure_reason, a.started_at, a.finished_at, a.version,
       a.created_at, a.updated_at
  FROM source_analyses a
  JOIN source_analysis_extractions e ON e.analysis_id = a.id
 WHERE e.extraction_id = $1
 ORDER BY a.created_at DESC, a.id
 LIMIT $2 OFFSET $3`

const countSourceAnalysesSQL = `
SELECT count(DISTINCT a.id)
  FROM source_analyses a
  JOIN source_analysis_extractions e ON e.analysis_id = a.id
 WHERE e.extraction_id = $1`

const deleteSourceAnalysisExtractionsSQL = `DELETE FROM source_analysis_extractions WHERE analysis_id = $1`
const deleteSourceAnalysisFindingsSQL = `DELETE FROM source_analysis_findings WHERE analysis_id = $1`
const deleteSourceAnalysisEvidenceSQL = `DELETE FROM source_analysis_evidence WHERE analysis_id = $1`

const insertSourceAnalysisExtractionSQL = `
INSERT INTO source_analysis_extractions (
    analysis_id, extraction_id, source_id, asset_checksum, parser_name, parser_version
) VALUES ($1, $2, $3, $4, $5, $6)`

const insertSourceAnalysisFindingSQL = `
INSERT INTO source_analysis_findings (analysis_id, id, kind, title, detail)
VALUES ($1, $2, $3, $4, $5)`

const insertSourceAnalysisEvidenceSQL = `
INSERT INTO source_analysis_evidence (
    analysis_id, id, extraction_id, segment_id, claim, text_hash, preview,
    page_start, page_end, slide_start, slide_end,
    paragraph_start, paragraph_end, char_start, char_end
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)`

const selectSourceAnalysisExtractionsSQL = `
SELECT extraction_id, source_id, asset_checksum, parser_name, parser_version
  FROM source_analysis_extractions
 WHERE analysis_id = $1
 ORDER BY extraction_id`

const selectSourceAnalysisFindingsSQL = `
SELECT id, kind, title, detail
  FROM source_analysis_findings
 WHERE analysis_id = $1
 ORDER BY id`

const selectSourceAnalysisEvidenceSQL = `
SELECT id, extraction_id, segment_id, claim, text_hash, preview,
       page_start, page_end, slide_start, slide_end,
       paragraph_start, paragraph_end, char_start, char_end
  FROM source_analysis_evidence
 WHERE analysis_id = $1
 ORDER BY id`

// Create inserts the analysis and its declared extractions, findings and
// evidence in one transaction.
func (r *SourceAnalysisRepository) Create(ctx context.Context, analysis *sourceanalysis.Analysis) error {
	if analysis == nil {
		return errors.New("postgres: create needs a source analysis")
	}
	return r.writeTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insertSourceAnalysisSQL,
			analysis.ID().String(),
			analysis.OwnerID(),
			string(analysis.Status()),
			analysis.InputFingerprint(),
			analysis.PromptID(),
			analysis.PromptVersion(),
			analysis.Provider(),
			analysis.Model(),
			analysis.FailureReason(),
			nullableTime(analysis.StartedAt()),
			nullableTime(analysis.FinishedAt()),
			analysis.CreatedAt(),
			analysis.UpdatedAt(),
		)
		if err != nil {
			return fmt.Errorf("postgres: insert source analysis %q: %w", analysis.ID().String(), err)
		}
		return replaceSourceAnalysisChildren(ctx, tx, analysis)
	})
}

// Update guards on the loaded version, then replaces the analysis children in
// one transaction. A succeeded analysis is immutable at the use-case level;
// this adapter writes exactly the state it is given.
func (r *SourceAnalysisRepository) Update(ctx context.Context, stored outbound.StoredSourceAnalysis) error {
	if stored.Analysis == nil {
		return errors.New("postgres: update needs a source analysis")
	}
	if stored.Version < 1 {
		return fmt.Errorf("postgres: update needs a loaded version, got %d", stored.Version)
	}
	analysis := stored.Analysis
	id := analysis.ID().String()

	return r.writeTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, updateSourceAnalysisSQL,
			id,
			string(analysis.Status()),
			analysis.Provider(),
			analysis.Model(),
			analysis.FailureReason(),
			nullableTime(analysis.StartedAt()),
			nullableTime(analysis.FinishedAt()),
			analysis.UpdatedAt(),
			stored.Version,
		)
		if err != nil {
			return fmt.Errorf("postgres: update source analysis %q: %w", id, err)
		}
		if tag.RowsAffected() == 0 {
			var exists bool
			if err := tx.QueryRow(ctx, sourceAnalysisExistsSQL, id).Scan(&exists); err != nil {
				return fmt.Errorf("postgres: check source analysis %q: %w", id, err)
			}
			if !exists {
				return outbound.ErrSourceAnalysisNotFound
			}
			return outbound.ErrSourceAnalysisConflict
		}
		if err := deleteSourceAnalysisChildren(ctx, tx, id); err != nil {
			return err
		}
		return replaceSourceAnalysisChildren(ctx, tx, analysis)
	})
}

// FindByID loads one analysis with its refs, findings and evidence.
func (r *SourceAnalysisRepository) FindByID(ctx context.Context, id sourceanalysis.ID) (outbound.StoredSourceAnalysis, error) {
	var stored outbound.StoredSourceAnalysis
	err := r.readTx(ctx, func(tx pgx.Tx) error {
		row, err := scanSourceAnalysis(tx.QueryRow(ctx, selectSourceAnalysisSQL, id.String()))
		if errors.Is(err, pgx.ErrNoRows) {
			return outbound.ErrSourceAnalysisNotFound
		}
		if err != nil {
			return fmt.Errorf("postgres: select source analysis %q: %w", id.String(), err)
		}
		analysis, err := loadSourceAnalysisChildren(ctx, tx, row)
		if err != nil {
			return err
		}
		stored = outbound.StoredSourceAnalysis{Analysis: analysis, Version: row.version}
		return nil
	})
	if err != nil {
		return outbound.StoredSourceAnalysis{}, err
	}
	return stored, nil
}

// ListByExtraction loads one page of analyses that declare the extraction.
func (r *SourceAnalysisRepository) ListByExtraction(ctx context.Context, extractionID sourceextraction.ID, filter outbound.SourceAnalysisFilter) ([]*sourceanalysis.Analysis, int, error) {
	if filter.Limit < 1 {
		return nil, 0, fmt.Errorf("postgres: list limit must be positive, got %d", filter.Limit)
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	items := make([]*sourceanalysis.Analysis, 0, filter.Limit)
	total := 0
	err := r.readTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectSourceAnalysisPageSQL, extractionID.String(), filter.Limit, filter.Offset)
		if err != nil {
			return fmt.Errorf("postgres: select analysis page: %w", err)
		}
		page := make([]sourceAnalysisRow, 0, filter.Limit)
		for rows.Next() {
			row, err := scanSourceAnalysis(rows)
			if err != nil {
				rows.Close()
				return fmt.Errorf("postgres: scan analysis row: %w", err)
			}
			page = append(page, row)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return fmt.Errorf("postgres: read analysis page: %w", err)
		}
		rows.Close()

		if err := tx.QueryRow(ctx, countSourceAnalysesSQL, extractionID.String()).Scan(&total); err != nil {
			return fmt.Errorf("postgres: count analyses of extraction %q: %w", extractionID.String(), err)
		}
		for _, row := range page {
			analysis, err := loadSourceAnalysisChildren(ctx, tx, row)
			if err != nil {
				return err
			}
			items = append(items, analysis)
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *SourceAnalysisRepository) writeTx(ctx context.Context, fn func(pgx.Tx) error) error {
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

func (r *SourceAnalysisRepository) readTx(ctx context.Context, fn func(pgx.Tx) error) error {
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

func deleteSourceAnalysisChildren(ctx context.Context, tx pgx.Tx, analysisID string) error {
	if _, err := tx.Exec(ctx, deleteSourceAnalysisEvidenceSQL, analysisID); err != nil {
		return fmt.Errorf("postgres: delete evidence of analysis %q: %w", analysisID, err)
	}
	if _, err := tx.Exec(ctx, deleteSourceAnalysisFindingsSQL, analysisID); err != nil {
		return fmt.Errorf("postgres: delete findings of analysis %q: %w", analysisID, err)
	}
	if _, err := tx.Exec(ctx, deleteSourceAnalysisExtractionsSQL, analysisID); err != nil {
		return fmt.Errorf("postgres: delete extractions of analysis %q: %w", analysisID, err)
	}
	return nil
}

func replaceSourceAnalysisChildren(ctx context.Context, tx pgx.Tx, analysis *sourceanalysis.Analysis) error {
	analysisID := analysis.ID().String()
	for _, ref := range analysis.Extractions() {
		if _, err := tx.Exec(ctx, insertSourceAnalysisExtractionSQL,
			analysisID, ref.ExtractionID, ref.SourceID, ref.AssetChecksum, ref.ParserName, ref.ParserVersion,
		); err != nil {
			return fmt.Errorf("postgres: insert analysis %q extraction %q: %w", analysisID, ref.ExtractionID, err)
		}
	}
	for _, finding := range analysis.Findings() {
		if _, err := tx.Exec(ctx, insertSourceAnalysisFindingSQL,
			analysisID, finding.ID(), string(finding.Kind()), finding.Title(), finding.Detail(),
		); err != nil {
			return fmt.Errorf("postgres: insert analysis %q finding %q: %w", analysisID, finding.ID(), err)
		}
	}
	for _, evidence := range analysis.Evidence() {
		if _, err := tx.Exec(ctx, insertSourceAnalysisEvidenceSQL,
			analysisID, evidence.ID(), evidence.ExtractionID(), evidence.SegmentID(),
			evidence.Claim(), evidence.TextHash(), evidence.Preview(),
			evidence.PageStart(), evidence.PageEnd(), evidence.SlideStart(), evidence.SlideEnd(),
			evidence.ParagraphStart(), evidence.ParagraphEnd(), evidence.CharStart(), evidence.CharEnd(),
		); err != nil {
			return fmt.Errorf("postgres: insert analysis %q evidence %q: %w", analysisID, evidence.ID(), err)
		}
	}
	return nil
}

type sourceAnalysisRow struct {
	id               string
	ownerID          string
	status           string
	inputFingerprint string
	promptID         string
	promptVersion    int
	provider         string
	model            string
	failureReason    string
	startedAt        *time.Time
	finishedAt       *time.Time
	version          int64
	createdAt        time.Time
	updatedAt        time.Time
}

func scanSourceAnalysis(row rowScanner) (sourceAnalysisRow, error) {
	var r sourceAnalysisRow
	err := row.Scan(
		&r.id, &r.ownerID, &r.status, &r.inputFingerprint, &r.promptID, &r.promptVersion,
		&r.provider, &r.model, &r.failureReason, &r.startedAt, &r.finishedAt, &r.version,
		&r.createdAt, &r.updatedAt,
	)
	return r, err
}

func loadSourceAnalysisChildren(ctx context.Context, tx pgx.Tx, row sourceAnalysisRow) (*sourceanalysis.Analysis, error) {
	refs, err := querySourceAnalysisExtractions(ctx, tx, row.id)
	if err != nil {
		return nil, err
	}
	findings, err := querySourceAnalysisFindings(ctx, tx, row.id)
	if err != nil {
		return nil, err
	}
	evidence, err := querySourceAnalysisEvidence(ctx, tx, row.id)
	if err != nil {
		return nil, err
	}

	id, err := sourceanalysis.NewID(row.id)
	if err != nil {
		return nil, fmt.Errorf("postgres: analysis %q: %w", row.id, err)
	}
	startedAt := time.Time{}
	if row.startedAt != nil {
		startedAt = *row.startedAt
	}
	finishedAt := time.Time{}
	if row.finishedAt != nil {
		finishedAt = *row.finishedAt
	}
	analysis, err := sourceanalysis.RestoreAnalysis(sourceanalysis.RestoreInput{
		ID:               id,
		OwnerID:          row.ownerID,
		Status:           sourceanalysis.Status(row.status),
		InputFingerprint: row.inputFingerprint,
		PromptID:         row.promptID,
		PromptVersion:    row.promptVersion,
		Provider:         row.provider,
		Model:            row.model,
		FailureReason:    row.failureReason,
		Extractions:      refs,
		Findings:         findings,
		Evidence:         evidence,
		StartedAt:        startedAt,
		FinishedAt:       finishedAt,
		CreatedAt:        row.createdAt,
		UpdatedAt:        row.updatedAt,
	})
	if err != nil {
		return nil, fmt.Errorf("postgres: analysis %q: %w", row.id, err)
	}
	return analysis, nil
}

func querySourceAnalysisExtractions(ctx context.Context, tx pgx.Tx, analysisID string) ([]sourceanalysis.ExtractionRef, error) {
	rows, err := tx.Query(ctx, selectSourceAnalysisExtractionsSQL, analysisID)
	if err != nil {
		return nil, fmt.Errorf("postgres: select extractions of analysis %q: %w", analysisID, err)
	}
	defer rows.Close()
	out := make([]sourceanalysis.ExtractionRef, 0)
	for rows.Next() {
		var ref sourceanalysis.ExtractionRef
		if err := rows.Scan(&ref.ExtractionID, &ref.SourceID, &ref.AssetChecksum, &ref.ParserName, &ref.ParserVersion); err != nil {
			return nil, fmt.Errorf("postgres: scan extraction of analysis %q: %w", analysisID, err)
		}
		out = append(out, ref)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read extractions of analysis %q: %w", analysisID, err)
	}
	return out, nil
}

func querySourceAnalysisFindings(ctx context.Context, tx pgx.Tx, analysisID string) ([]sourceanalysis.Finding, error) {
	rows, err := tx.Query(ctx, selectSourceAnalysisFindingsSQL, analysisID)
	if err != nil {
		return nil, fmt.Errorf("postgres: select findings of analysis %q: %w", analysisID, err)
	}
	defer rows.Close()
	out := make([]sourceanalysis.Finding, 0)
	for rows.Next() {
		var id, kind, title, detail string
		if err := rows.Scan(&id, &kind, &title, &detail); err != nil {
			return nil, fmt.Errorf("postgres: scan finding of analysis %q: %w", analysisID, err)
		}
		finding, err := sourceanalysis.NewFinding(sourceanalysis.FindingInput{
			ID: id, Kind: sourceanalysis.FindingKind(kind), Title: title, Detail: detail,
		})
		if err != nil {
			return nil, fmt.Errorf("postgres: analysis %q finding %q: %w", analysisID, id, err)
		}
		out = append(out, finding)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read findings of analysis %q: %w", analysisID, err)
	}
	return out, nil
}

func querySourceAnalysisEvidence(ctx context.Context, tx pgx.Tx, analysisID string) ([]sourceanalysis.Evidence, error) {
	rows, err := tx.Query(ctx, selectSourceAnalysisEvidenceSQL, analysisID)
	if err != nil {
		return nil, fmt.Errorf("postgres: select evidence of analysis %q: %w", analysisID, err)
	}
	defer rows.Close()
	out := make([]sourceanalysis.Evidence, 0)
	for rows.Next() {
		var in sourceanalysis.EvidenceInput
		if err := rows.Scan(
			&in.ID, &in.ExtractionID, &in.SegmentID, &in.Claim, &in.TextHash, &in.Preview,
			&in.PageStart, &in.PageEnd, &in.SlideStart, &in.SlideEnd,
			&in.ParagraphStart, &in.ParagraphEnd, &in.CharStart, &in.CharEnd,
		); err != nil {
			return nil, fmt.Errorf("postgres: scan evidence of analysis %q: %w", analysisID, err)
		}
		evidence, err := sourceanalysis.NewEvidence(in)
		if err != nil {
			return nil, fmt.Errorf("postgres: analysis %q evidence %q: %w", analysisID, in.ID, err)
		}
		out = append(out, evidence)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read evidence of analysis %q: %w", analysisID, err)
	}
	return out, nil
}
