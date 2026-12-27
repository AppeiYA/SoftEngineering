package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	domainreferencesource "github.com/seplatform/backend/internal/domain/referencesource"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// ReferenceSourceRepository is the PostgreSQL implementation of
// outbound.ReferenceSourceRepository.
//
// The source and its asset metadata live in two tables. Every write covers the
// whole aggregate in one transaction, and every read runs in one read-only
// REPEATABLE READ transaction. File bytes are not stored here.
type ReferenceSourceRepository struct {
	db DB
}

var _ outbound.ReferenceSourceRepository = (*ReferenceSourceRepository)(nil)

// NewReferenceSourceRepository builds the adapter around a database handle.
func NewReferenceSourceRepository(db DB) *ReferenceSourceRepository {
	return &ReferenceSourceRepository{db: db}
}

const insertReferenceSourceSQL = `
INSERT INTO reference_sources (
    id, title, source_type, authors, edition, publication_year, publisher, url,
    version_label, isbn, language, access_policy, allow_processing, allow_quotation,
    allow_redistribution, max_excerpt_chars, rights_holder, license_note, owner_id,
    status, version, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, 1, $21, $22)`

const updateReferenceSourceSQL = `
UPDATE reference_sources
   SET title = $2,
       source_type = $3,
       authors = $4,
       edition = $5,
       publication_year = $6,
       publisher = $7,
       url = $8,
       version_label = $9,
       isbn = $10,
       language = $11,
       access_policy = $12,
       allow_processing = $13,
       allow_quotation = $14,
       allow_redistribution = $15,
       max_excerpt_chars = $16,
       rights_holder = $17,
       license_note = $18,
       owner_id = $19,
       status = $20,
       updated_at = $21,
       version = version + 1
 WHERE id = $1 AND version = $22`

const referenceSourceExistsSQL = `SELECT EXISTS (SELECT 1 FROM reference_sources WHERE id = $1)`

const selectReferenceSourceSQL = `
SELECT id, title, source_type, authors, edition, publication_year, publisher, url,
       version_label, isbn, language, access_policy, allow_processing, allow_quotation,
       allow_redistribution, max_excerpt_chars, rights_holder, license_note, owner_id,
       status, version, created_at, updated_at
  FROM reference_sources
 WHERE id = $1`

const selectReferenceSourcePageSQL = `
SELECT id, title, source_type, authors, edition, publication_year, publisher, url,
       version_label, isbn, language, access_policy, allow_processing, allow_quotation,
       allow_redistribution, max_excerpt_chars, rights_holder, license_note, owner_id,
       status, version, created_at, updated_at
  FROM reference_sources
 ORDER BY created_at DESC, id
 LIMIT $1 OFFSET $2`

const countReferenceSourcesSQL = `SELECT count(*) FROM reference_sources`

const selectReferenceSourcePageByOwnerSQL = `
SELECT id, title, source_type, authors, edition, publication_year, publisher, url,
       version_label, isbn, language, access_policy, allow_processing, allow_quotation,
       allow_redistribution, max_excerpt_chars, rights_holder, license_note, owner_id,
       status, version, created_at, updated_at
  FROM reference_sources
 WHERE owner_id = $1
 ORDER BY created_at DESC, id
 LIMIT $2 OFFSET $3`

const countReferenceSourcesByOwnerSQL = `SELECT count(*) FROM reference_sources WHERE owner_id = $1`

const deleteReferenceSourceAssetsSQL = `DELETE FROM reference_source_assets WHERE source_id = $1`

const insertReferenceSourceAssetSQL = `
INSERT INTO reference_source_assets (
    id, source_id, storage_key, original_filename, content_type, size_bytes,
    checksum, status, uploaded_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`

const selectReferenceSourceAssetsSQL = `
SELECT id, storage_key, original_filename, content_type, size_bytes, checksum, status, uploaded_at
  FROM reference_source_assets
 WHERE source_id = $1
 ORDER BY uploaded_at, id`

const selectReferenceSourceAssetsBySourceIDsSQL = `
SELECT source_id, id, storage_key, original_filename, content_type, size_bytes, checksum, status, uploaded_at
  FROM reference_source_assets
 WHERE source_id = ANY($1)
 ORDER BY source_id, uploaded_at, id`

// Create inserts the source and its asset metadata in one transaction.
func (r *ReferenceSourceRepository) Create(ctx context.Context, source *domainreferencesource.ReferenceSource) error {
	if source == nil {
		return errors.New("postgres: create needs a reference source")
	}
	return r.writeTx(ctx, func(tx pgx.Tx) error {
		b := source.Bibliographic()
		p := source.Policies()
		_, err := tx.Exec(ctx, insertReferenceSourceSQL,
			source.ID().String(),
			source.Title().String(),
			string(source.SourceType()),
			b.Authors(),
			b.Edition(),
			b.PublicationYear(),
			b.Publisher(),
			b.URL(),
			b.VersionLabel(),
			b.ISBN(),
			b.Language(),
			string(source.AccessPolicy()),
			p.AllowProcessing(),
			p.AllowQuotation(),
			p.AllowRedistribution(),
			p.MaxExcerptChars(),
			source.RightsHolder(),
			source.LicenseNote(),
			source.OwnerID(),
			string(source.Status()),
			source.CreatedAt(),
			source.UpdatedAt(),
		)
		if err != nil {
			return fmt.Errorf("postgres: insert reference source %q: %w", source.ID().String(), err)
		}
		return insertReferenceSourceAssets(ctx, tx, source)
	})
}

// Update replaces the source and its asset metadata in one transaction, but
// only while the stored version matches stored.Version.
func (r *ReferenceSourceRepository) Update(ctx context.Context, stored outbound.StoredReferenceSource) error {
	if stored.Source == nil {
		return errors.New("postgres: update needs a reference source")
	}
	if stored.Version < 1 {
		return fmt.Errorf("postgres: update needs a loaded version, got %d", stored.Version)
	}
	source := stored.Source
	id := source.ID().String()

	return r.writeTx(ctx, func(tx pgx.Tx) error {
		b := source.Bibliographic()
		p := source.Policies()
		tag, err := tx.Exec(ctx, updateReferenceSourceSQL,
			id,
			source.Title().String(),
			string(source.SourceType()),
			b.Authors(),
			b.Edition(),
			b.PublicationYear(),
			b.Publisher(),
			b.URL(),
			b.VersionLabel(),
			b.ISBN(),
			b.Language(),
			string(source.AccessPolicy()),
			p.AllowProcessing(),
			p.AllowQuotation(),
			p.AllowRedistribution(),
			p.MaxExcerptChars(),
			source.RightsHolder(),
			source.LicenseNote(),
			source.OwnerID(),
			string(source.Status()),
			source.UpdatedAt(),
			stored.Version,
		)
		if err != nil {
			return fmt.Errorf("postgres: update reference source %q: %w", id, err)
		}
		if tag.RowsAffected() == 0 {
			var exists bool
			if err := tx.QueryRow(ctx, referenceSourceExistsSQL, id).Scan(&exists); err != nil {
				return fmt.Errorf("postgres: check reference source %q: %w", id, err)
			}
			if !exists {
				return outbound.ErrReferenceSourceNotFound
			}
			return outbound.ErrReferenceSourceConflict
		}
		if _, err := tx.Exec(ctx, deleteReferenceSourceAssetsSQL, id); err != nil {
			return fmt.Errorf("postgres: delete source assets of %q: %w", id, err)
		}
		return insertReferenceSourceAssets(ctx, tx, source)
	})
}

// FindByID loads the source and its assets from one snapshot.
func (r *ReferenceSourceRepository) FindByID(ctx context.Context, id domainreferencesource.ID) (outbound.StoredReferenceSource, error) {
	var stored outbound.StoredReferenceSource
	err := r.readTx(ctx, func(tx pgx.Tx) error {
		row, err := scanReferenceSource(tx.QueryRow(ctx, selectReferenceSourceSQL, id.String()))
		if errors.Is(err, pgx.ErrNoRows) {
			return outbound.ErrReferenceSourceNotFound
		}
		if err != nil {
			return fmt.Errorf("postgres: select reference source %q: %w", id.String(), err)
		}
		assets, err := queryReferenceSourceAssets(ctx, tx, id.String())
		if err != nil {
			return err
		}
		source, err := buildReferenceSource(row, assets)
		if err != nil {
			return err
		}
		stored = outbound.StoredReferenceSource{Source: source, Version: row.version}
		return nil
	})
	if err != nil {
		return outbound.StoredReferenceSource{}, err
	}
	return stored, nil
}

// List loads one page of sources with their assets and the total count.
func (r *ReferenceSourceRepository) List(ctx context.Context, filter outbound.ReferenceSourceFilter) ([]*domainreferencesource.ReferenceSource, int, error) {
	if filter.Limit < 1 {
		return nil, 0, fmt.Errorf("postgres: list limit must be positive, got %d", filter.Limit)
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	items := make([]*domainreferencesource.ReferenceSource, 0, filter.Limit)
	total := 0
	pageSQL := selectReferenceSourcePageSQL
	pageArgs := []any{filter.Limit, filter.Offset}
	countSQL := countReferenceSourcesSQL
	countArgs := []any{}
	if filter.OwnerID != "" {
		pageSQL = selectReferenceSourcePageByOwnerSQL
		pageArgs = []any{filter.OwnerID, filter.Limit, filter.Offset}
		countSQL = countReferenceSourcesByOwnerSQL
		countArgs = []any{filter.OwnerID}
	}
	err := r.readTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, pageSQL, pageArgs...)
		if err != nil {
			return fmt.Errorf("postgres: select reference source page: %w", err)
		}
		page := make([]referenceSourceRow, 0, filter.Limit)
		for rows.Next() {
			row, err := scanReferenceSource(rows)
			if err != nil {
				rows.Close()
				return fmt.Errorf("postgres: scan reference source row: %w", err)
			}
			page = append(page, row)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return fmt.Errorf("postgres: read reference source page: %w", err)
		}
		rows.Close()

		if err := tx.QueryRow(ctx, countSQL, countArgs...).Scan(&total); err != nil {
			return fmt.Errorf("postgres: count reference sources: %w", err)
		}
		if len(page) == 0 {
			return nil
		}
		ids := make([]string, 0, len(page))
		for _, row := range page {
			ids = append(ids, row.id)
		}
		assetsBySource, err := queryReferenceSourceAssetsBySourceIDs(ctx, tx, ids)
		if err != nil {
			return err
		}
		for _, row := range page {
			source, err := buildReferenceSource(row, assetsBySource[row.id])
			if err != nil {
				return err
			}
			items = append(items, source)
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *ReferenceSourceRepository) writeTx(ctx context.Context, fn func(pgx.Tx) error) error {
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

func (r *ReferenceSourceRepository) readTx(ctx context.Context, fn func(pgx.Tx) error) error {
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

func insertReferenceSourceAssets(ctx context.Context, tx pgx.Tx, source *domainreferencesource.ReferenceSource) error {
	for _, a := range source.Assets() {
		if _, err := tx.Exec(ctx, insertReferenceSourceAssetSQL,
			a.ID().String(),
			source.ID().String(),
			a.StorageKey(),
			a.OriginalFilename(),
			a.ContentType(),
			a.SizeBytes(),
			a.Checksum(),
			string(a.Status()),
			a.UploadedAt(),
		); err != nil {
			return fmt.Errorf("postgres: insert source %q asset %q: %w", source.ID().String(), a.ID().String(), err)
		}
	}
	return nil
}

type referenceSourceRow struct {
	id                  string
	title               string
	sourceType          string
	authors             string
	edition             string
	publicationYear     int
	publisher           string
	url                 string
	versionLabel        string
	isbn                string
	language            string
	accessPolicy        string
	allowProcessing     bool
	allowQuotation      bool
	allowRedistribution bool
	maxExcerptChars     int
	rightsHolder        string
	licenseNote         string
	ownerID             string
	status              string
	version             int64
	createdAt           time.Time
	updatedAt           time.Time
}

type referenceSourceAssetRow struct {
	sourceID         string
	id               string
	storageKey       string
	originalFilename string
	contentType      string
	sizeBytes        int64
	checksum         string
	status           string
	uploadedAt       time.Time
}

func scanReferenceSource(row rowScanner) (referenceSourceRow, error) {
	var r referenceSourceRow
	err := row.Scan(
		&r.id, &r.title, &r.sourceType, &r.authors, &r.edition, &r.publicationYear,
		&r.publisher, &r.url, &r.versionLabel, &r.isbn, &r.language, &r.accessPolicy,
		&r.allowProcessing, &r.allowQuotation, &r.allowRedistribution, &r.maxExcerptChars,
		&r.rightsHolder, &r.licenseNote, &r.ownerID, &r.status, &r.version,
		&r.createdAt, &r.updatedAt,
	)
	return r, err
}

func queryReferenceSourceAssets(ctx context.Context, tx pgx.Tx, sourceID string) ([]referenceSourceAssetRow, error) {
	rows, err := tx.Query(ctx, selectReferenceSourceAssetsSQL, sourceID)
	if err != nil {
		return nil, fmt.Errorf("postgres: select assets of source %q: %w", sourceID, err)
	}
	defer rows.Close()
	out := make([]referenceSourceAssetRow, 0)
	for rows.Next() {
		var r referenceSourceAssetRow
		r.sourceID = sourceID
		if err := rows.Scan(&r.id, &r.storageKey, &r.originalFilename, &r.contentType, &r.sizeBytes, &r.checksum, &r.status, &r.uploadedAt); err != nil {
			return nil, fmt.Errorf("postgres: scan asset of source %q: %w", sourceID, err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read assets of source %q: %w", sourceID, err)
	}
	return out, nil
}

func queryReferenceSourceAssetsBySourceIDs(ctx context.Context, tx pgx.Tx, sourceIDs []string) (map[string][]referenceSourceAssetRow, error) {
	rows, err := tx.Query(ctx, selectReferenceSourceAssetsBySourceIDsSQL, sourceIDs)
	if err != nil {
		return nil, fmt.Errorf("postgres: select assets for %d sources: %w", len(sourceIDs), err)
	}
	defer rows.Close()
	out := make(map[string][]referenceSourceAssetRow, len(sourceIDs))
	for rows.Next() {
		var r referenceSourceAssetRow
		if err := rows.Scan(&r.sourceID, &r.id, &r.storageKey, &r.originalFilename, &r.contentType, &r.sizeBytes, &r.checksum, &r.status, &r.uploadedAt); err != nil {
			return nil, fmt.Errorf("postgres: scan asset row: %w", err)
		}
		out[r.sourceID] = append(out[r.sourceID], r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read asset rows: %w", err)
	}
	return out, nil
}

func buildReferenceSource(row referenceSourceRow, assetRows []referenceSourceAssetRow) (*domainreferencesource.ReferenceSource, error) {
	id, err := domainreferencesource.NewID(row.id)
	if err != nil {
		return nil, fmt.Errorf("postgres: source %q: %w", row.id, err)
	}
	title, err := domainreferencesource.NewTitle(row.title)
	if err != nil {
		return nil, fmt.Errorf("postgres: source %q: %w", row.id, err)
	}
	sourceType, err := domainreferencesource.ParseSourceType(row.sourceType)
	if err != nil {
		return nil, fmt.Errorf("postgres: source %q: %w", row.id, err)
	}
	bibliographic, err := domainreferencesource.NewBibliographic(
		row.authors, row.edition, row.publicationYear, row.publisher, row.url,
		row.versionLabel, row.isbn, row.language,
	)
	if err != nil {
		return nil, fmt.Errorf("postgres: source %q: %w", row.id, err)
	}
	accessPolicy, err := domainreferencesource.ParseAccessPolicy(row.accessPolicy)
	if err != nil {
		return nil, fmt.Errorf("postgres: source %q: %w", row.id, err)
	}
	policies, err := domainreferencesource.NewPolicies(row.allowProcessing, row.allowQuotation, row.allowRedistribution, row.maxExcerptChars)
	if err != nil {
		return nil, fmt.Errorf("postgres: source %q: %w", row.id, err)
	}
	assets := make([]domainreferencesource.SourceAsset, 0, len(assetRows))
	for _, ar := range assetRows {
		assetID, err := domainreferencesource.NewAssetID(ar.id)
		if err != nil {
			return nil, fmt.Errorf("postgres: source %q asset %q: %w", row.id, ar.id, err)
		}
		asset, err := domainreferencesource.RestoreSourceAsset(
			assetID, ar.storageKey, ar.originalFilename, ar.contentType,
			ar.sizeBytes, ar.checksum, domainreferencesource.AssetStatus(ar.status), ar.uploadedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("postgres: source %q asset %q: %w", row.id, ar.id, err)
		}
		assets = append(assets, asset)
	}

	source, err := domainreferencesource.RestoreReferenceSource(
		id, title, sourceType, bibliographic, accessPolicy, policies,
		row.rightsHolder, row.licenseNote, row.ownerID,
		domainreferencesource.Status(row.status), assets, row.createdAt, row.updatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("postgres: source %q: %w", row.id, err)
	}
	return source, nil
}
