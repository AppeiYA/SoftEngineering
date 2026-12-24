-- A source analysis is one structured reading of one or more exact extraction
-- attempts. Evidence points at exact segments of declared extractions, with a
-- snapshot of the text hash and locators at analysis time. The extracted text
-- itself stays in the extraction artifact in object storage.
CREATE TABLE source_analyses (
    id                TEXT        NOT NULL,
    owner_id          TEXT        NOT NULL,
    status            TEXT        NOT NULL,
    input_fingerprint TEXT        NOT NULL,
    prompt_id         TEXT        NOT NULL,
    prompt_version    INTEGER     NOT NULL,
    provider          TEXT        NOT NULL DEFAULT '',
    model             TEXT        NOT NULL DEFAULT '',
    failure_reason    TEXT        NOT NULL DEFAULT '',
    started_at        TIMESTAMPTZ,
    finished_at       TIMESTAMPTZ,
    version           BIGINT      NOT NULL DEFAULT 1,
    created_at        TIMESTAMPTZ NOT NULL,
    updated_at        TIMESTAMPTZ NOT NULL,
    CONSTRAINT source_analyses_pkey PRIMARY KEY (id),
    CONSTRAINT source_analyses_id_check CHECK (char_length(id) BETWEEN 1 AND 100),
    CONSTRAINT source_analyses_owner_check CHECK (char_length(trim(owner_id)) BETWEEN 1 AND 100),
    CONSTRAINT source_analyses_status_check CHECK (status IN ('pending', 'running', 'succeeded', 'failed', 'superseded')),
    CONSTRAINT source_analyses_fingerprint_check CHECK (char_length(trim(input_fingerprint)) BETWEEN 1 AND 128),
    CONSTRAINT source_analyses_prompt_check CHECK (char_length(trim(prompt_id)) BETWEEN 1 AND 100),
    CONSTRAINT source_analyses_prompt_version_check CHECK (prompt_version >= 1),
    CONSTRAINT source_analyses_provider_check CHECK (char_length(provider) <= 100),
    CONSTRAINT source_analyses_model_check CHECK (char_length(model) <= 200),
    CONSTRAINT source_analyses_failure_check CHECK (
        (status = 'failed' AND char_length(trim(failure_reason)) BETWEEN 1 AND 2000)
        OR (status <> 'failed' AND char_length(failure_reason) <= 2000)
    ),
    CONSTRAINT source_analyses_success_check CHECK (
        status <> 'succeeded' OR (char_length(trim(provider)) > 0 AND char_length(trim(model)) > 0)
    ),
    CONSTRAINT source_analyses_times_check CHECK (updated_at >= created_at),
    CONSTRAINT source_analyses_version_check CHECK (version >= 1)
);

CREATE INDEX source_analyses_owner_idx ON source_analyses (owner_id, created_at DESC);

-- The exact extraction set the analysis read, with the snapshot that governed
-- the analysis. Extractions are superseded, never deleted, so the FK uses
-- ON DELETE RESTRICT and lost provenance becomes visible.
CREATE TABLE source_analysis_extractions (
    analysis_id    TEXT NOT NULL,
    extraction_id  TEXT NOT NULL,
    source_id      TEXT NOT NULL,
    asset_checksum TEXT NOT NULL,
    parser_name    TEXT NOT NULL,
    parser_version TEXT NOT NULL,
    CONSTRAINT source_analysis_extractions_pkey PRIMARY KEY (analysis_id, extraction_id),
    CONSTRAINT source_analysis_extractions_analysis_fk FOREIGN KEY (analysis_id)
        REFERENCES source_analyses (id) ON DELETE CASCADE,
    CONSTRAINT source_analysis_extractions_extraction_fk FOREIGN KEY (extraction_id)
        REFERENCES source_extractions (id) ON DELETE RESTRICT,
    CONSTRAINT source_analysis_extractions_checksum_check CHECK (char_length(trim(asset_checksum)) BETWEEN 1 AND 128),
    CONSTRAINT source_analysis_extractions_parser_check CHECK (
        char_length(trim(parser_name)) BETWEEN 1 AND 100
        AND char_length(trim(parser_version)) BETWEEN 1 AND 50
    )
);

CREATE INDEX source_analysis_extractions_extraction_idx
    ON source_analysis_extractions (extraction_id);

CREATE TABLE source_analysis_findings (
    analysis_id TEXT NOT NULL,
    id          TEXT NOT NULL,
    kind        TEXT NOT NULL,
    title       TEXT NOT NULL,
    detail      TEXT NOT NULL,
    CONSTRAINT source_analysis_findings_pkey PRIMARY KEY (analysis_id, id),
    CONSTRAINT source_analysis_findings_analysis_fk FOREIGN KEY (analysis_id)
        REFERENCES source_analyses (id) ON DELETE CASCADE,
    CONSTRAINT source_analysis_findings_id_check CHECK (char_length(id) BETWEEN 1 AND 100),
    CONSTRAINT source_analysis_findings_kind_check CHECK (kind IN ('concept', 'terminology', 'difficulty', 'prerequisite', 'topic')),
    CONSTRAINT source_analysis_findings_title_check CHECK (char_length(trim(title)) BETWEEN 1 AND 300),
    CONSTRAINT source_analysis_findings_detail_check CHECK (char_length(trim(detail)) BETWEEN 1 AND 2000)
);

-- Evidence can point only at a segment of an extraction that belongs to the
-- declared extraction set: the composite FK to source_analysis_extractions
-- enforces that invariant, and the composite FK to the segments table
-- enforces that the segment exists inside that exact extraction.
CREATE TABLE source_analysis_evidence (
    analysis_id     TEXT    NOT NULL,
    id              TEXT    NOT NULL,
    extraction_id   TEXT    NOT NULL,
    segment_id      TEXT    NOT NULL,
    claim           TEXT    NOT NULL,
    text_hash       TEXT    NOT NULL,
    preview         TEXT    NOT NULL DEFAULT '',
    page_start      INTEGER NOT NULL DEFAULT 0,
    page_end        INTEGER NOT NULL DEFAULT 0,
    slide_start     INTEGER NOT NULL DEFAULT 0,
    slide_end       INTEGER NOT NULL DEFAULT 0,
    paragraph_start INTEGER NOT NULL DEFAULT 0,
    paragraph_end   INTEGER NOT NULL DEFAULT 0,
    char_start      INTEGER NOT NULL DEFAULT 0,
    char_end        INTEGER NOT NULL DEFAULT 0,
    CONSTRAINT source_analysis_evidence_pkey PRIMARY KEY (analysis_id, id),
    CONSTRAINT source_analysis_evidence_extraction_fk
        FOREIGN KEY (analysis_id, extraction_id)
        REFERENCES source_analysis_extractions (analysis_id, extraction_id) ON DELETE CASCADE,
    CONSTRAINT source_analysis_evidence_segment_fk
        FOREIGN KEY (extraction_id, segment_id)
        REFERENCES source_extraction_segments (extraction_id, id) ON DELETE RESTRICT,
    CONSTRAINT source_analysis_evidence_id_check CHECK (char_length(id) BETWEEN 1 AND 100),
    CONSTRAINT source_analysis_evidence_claim_check CHECK (char_length(trim(claim)) BETWEEN 1 AND 1000),
    CONSTRAINT source_analysis_evidence_hash_check CHECK (char_length(trim(text_hash)) BETWEEN 1 AND 128),
    CONSTRAINT source_analysis_evidence_preview_check CHECK (char_length(preview) <= 500),
    CONSTRAINT source_analysis_evidence_locator_check CHECK (
        page_start >= 0 AND page_end >= 0 AND slide_start >= 0 AND slide_end >= 0
        AND paragraph_start >= 0 AND paragraph_end >= 0 AND char_start >= 0 AND char_end >= 0
    )
);

CREATE INDEX source_analysis_evidence_segment_idx
    ON source_analysis_evidence (extraction_id, segment_id);
