-- An extraction is one immutable attempt to process one exact asset. The
-- composite asset FK makes it impossible to record an extraction for an asset
-- owned by a different source.
ALTER TABLE reference_source_assets
    ADD CONSTRAINT reference_source_assets_source_id_id_uniq UNIQUE (source_id, id);

CREATE TABLE source_extractions (
    id                TEXT        NOT NULL,
    source_id         TEXT        NOT NULL,
    asset_id          TEXT        NOT NULL,
    asset_checksum    TEXT        NOT NULL,
    extraction_number INTEGER     NOT NULL,
    status            TEXT        NOT NULL,
    parser_name       TEXT        NOT NULL DEFAULT '',
    parser_version    TEXT        NOT NULL DEFAULT '',
    artifact_ref      TEXT        NOT NULL DEFAULT '',
    failure_reason    TEXT        NOT NULL DEFAULT '',
    started_at        TIMESTAMPTZ,
    finished_at       TIMESTAMPTZ,
    version           BIGINT      NOT NULL DEFAULT 1,
    created_at        TIMESTAMPTZ NOT NULL,
    updated_at        TIMESTAMPTZ NOT NULL,
    CONSTRAINT source_extractions_pkey PRIMARY KEY (id),
    CONSTRAINT source_extractions_source_fk FOREIGN KEY (source_id)
        REFERENCES reference_sources (id) ON DELETE CASCADE,
    CONSTRAINT source_extractions_asset_fk FOREIGN KEY (source_id, asset_id)
        REFERENCES reference_source_assets (source_id, id) ON DELETE RESTRICT,
    CONSTRAINT source_extractions_source_number_uniq UNIQUE (source_id, extraction_number),
    CONSTRAINT source_extractions_id_check CHECK (char_length(id) BETWEEN 1 AND 100),
    CONSTRAINT source_extractions_checksum_check CHECK (char_length(trim(asset_checksum)) BETWEEN 1 AND 128),
    CONSTRAINT source_extractions_number_check CHECK (extraction_number >= 1),
    CONSTRAINT source_extractions_status_check CHECK (status IN ('pending', 'running', 'succeeded', 'failed', 'superseded')),
    CONSTRAINT source_extractions_parser_check CHECK (
        status <> 'succeeded'
        OR (char_length(trim(parser_name)) > 0 AND char_length(trim(parser_version)) > 0)
    ),
    CONSTRAINT source_extractions_artifact_check CHECK (status <> 'succeeded' OR char_length(trim(artifact_ref)) > 0),
    CONSTRAINT source_extractions_failure_check CHECK (status <> 'failed' OR char_length(trim(failure_reason)) > 0),
    CONSTRAINT source_extractions_times_check CHECK (updated_at >= created_at),
    CONSTRAINT source_extractions_version_check CHECK (version >= 1)
);

-- Equivalent successful parser runs for the same exact bytes should not be
-- duplicated. Pending or failed retries are still allowed.
CREATE UNIQUE INDEX source_extractions_successful_run_idx
    ON source_extractions (source_id, asset_id, asset_checksum, parser_name, parser_version)
    WHERE status = 'succeeded';

CREATE TABLE source_extraction_segments (
    extraction_id   TEXT    NOT NULL,
    id              TEXT    NOT NULL,
    parent_id       TEXT    NOT NULL DEFAULT '',
    kind            TEXT    NOT NULL,
    label           TEXT    NOT NULL DEFAULT '',
    page_start      INTEGER NOT NULL DEFAULT 0,
    page_end        INTEGER NOT NULL DEFAULT 0,
    slide_start     INTEGER NOT NULL DEFAULT 0,
    slide_end       INTEGER NOT NULL DEFAULT 0,
    chapter_label   TEXT    NOT NULL DEFAULT '',
    section_label   TEXT    NOT NULL DEFAULT '',
    paragraph_start INTEGER NOT NULL DEFAULT 0,
    paragraph_end   INTEGER NOT NULL DEFAULT 0,
    char_start      INTEGER NOT NULL DEFAULT 0,
    char_end        INTEGER NOT NULL DEFAULT 0,
    order_index     INTEGER NOT NULL,
    text_hash       TEXT    NOT NULL,
    preview         TEXT    NOT NULL DEFAULT '',
    CONSTRAINT source_extraction_segments_pkey PRIMARY KEY (extraction_id, id),
    CONSTRAINT source_extraction_segments_extraction_fk FOREIGN KEY (extraction_id)
        REFERENCES source_extractions (id) ON DELETE CASCADE,
    CONSTRAINT source_extraction_segments_order_uniq UNIQUE (extraction_id, order_index),
    CONSTRAINT source_extraction_segments_id_check CHECK (char_length(id) BETWEEN 1 AND 100),
    CONSTRAINT source_extraction_segments_kind_check CHECK (kind IN ('page', 'chapter', 'slide', 'section', 'paragraph')),
    CONSTRAINT source_extraction_segments_order_check CHECK (order_index >= 1),
    CONSTRAINT source_extraction_segments_hash_check CHECK (char_length(trim(text_hash)) BETWEEN 1 AND 128),
    CONSTRAINT source_extraction_segments_preview_check CHECK (char_length(preview) <= 500),
    CONSTRAINT source_extraction_segments_locator_check CHECK (
        page_start >= 0 AND page_end >= 0 AND slide_start >= 0 AND slide_end >= 0
        AND paragraph_start >= 0 AND paragraph_end >= 0 AND char_start >= 0 AND char_end >= 0
    )
);

-- Minimal provider-independent background queue. A worker claims rows with
-- FOR UPDATE SKIP LOCKED and renews the lease through updated_at.
CREATE TABLE jobs (
    id              TEXT        NOT NULL,
    type            TEXT        NOT NULL,
    payload         BYTEA       NOT NULL,
    status          TEXT        NOT NULL DEFAULT 'pending',
    attempts        INTEGER     NOT NULL DEFAULT 0,
    available_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_by       TEXT        NOT NULL DEFAULT '',
    locked_until    TIMESTAMPTZ,
    last_error      TEXT        NOT NULL DEFAULT '',
    idempotency_key TEXT        NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT jobs_pkey PRIMARY KEY (id),
    CONSTRAINT jobs_status_check CHECK (status IN ('pending', 'running', 'succeeded', 'failed')),
    CONSTRAINT jobs_attempts_check CHECK (attempts >= 0),
    CONSTRAINT jobs_idempotency_uniq UNIQUE (idempotency_key)
);

CREATE INDEX jobs_claim_idx ON jobs (status, available_at);
