-- Reference sources are their own aggregate. File bytes live in object storage;
-- this table stores only the bibliographic and policy metadata.
CREATE TABLE reference_sources (
    id                     TEXT        NOT NULL,
    title                  TEXT        NOT NULL,
    source_type            TEXT        NOT NULL,
    authors                TEXT        NOT NULL DEFAULT '',
    edition                TEXT        NOT NULL DEFAULT '',
    publication_year       INTEGER     NOT NULL DEFAULT 0,
    publisher              TEXT        NOT NULL DEFAULT '',
    url                    TEXT        NOT NULL DEFAULT '',
    version_label          TEXT        NOT NULL DEFAULT '',
    isbn                   TEXT        NOT NULL DEFAULT '',
    language               TEXT        NOT NULL DEFAULT '',
    access_policy          TEXT        NOT NULL,
    allow_processing       BOOLEAN     NOT NULL DEFAULT TRUE,
    allow_quotation        BOOLEAN     NOT NULL DEFAULT FALSE,
    allow_redistribution   BOOLEAN     NOT NULL DEFAULT FALSE,
    max_excerpt_chars      INTEGER     NOT NULL DEFAULT 0,
    rights_holder          TEXT        NOT NULL DEFAULT '',
    license_note           TEXT        NOT NULL DEFAULT '',
    owner_id               TEXT        NOT NULL DEFAULT '',
    status                 TEXT        NOT NULL,
    version                BIGINT      NOT NULL DEFAULT 1,
    created_at             TIMESTAMPTZ NOT NULL,
    updated_at             TIMESTAMPTZ NOT NULL,
    CONSTRAINT reference_sources_pkey PRIMARY KEY (id),
    CONSTRAINT reference_sources_id_check CHECK (char_length(id) BETWEEN 1 AND 100),
    CONSTRAINT reference_sources_title_check CHECK (char_length(trim(title)) BETWEEN 1 AND 300),
    CONSTRAINT reference_sources_type_check CHECK (source_type IN ('textbook', 'book', 'pdf', 'slides', 'paper', 'article', 'documentation', 'standard', 'other')),
    CONSTRAINT reference_sources_year_check CHECK (publication_year = 0 OR publication_year BETWEEN 1000 AND 3000),
    CONSTRAINT reference_sources_authors_check CHECK (char_length(authors) <= 500),
    CONSTRAINT reference_sources_edition_check CHECK (char_length(edition) <= 100),
    CONSTRAINT reference_sources_publisher_check CHECK (char_length(publisher) <= 300),
    CONSTRAINT reference_sources_url_check CHECK (char_length(url) <= 2048),
    CONSTRAINT reference_sources_version_label_check CHECK (char_length(version_label) <= 100),
    CONSTRAINT reference_sources_isbn_check CHECK (char_length(isbn) <= 32),
    CONSTRAINT reference_sources_language_check CHECK (char_length(language) <= 50),
    CONSTRAINT reference_sources_access_check CHECK (access_policy IN ('public', 'private_upload', 'licensed_internal', 'restricted')),
    CONSTRAINT reference_sources_quotation_check CHECK (
        (allow_quotation AND max_excerpt_chars BETWEEN 1 AND 5000)
        OR (NOT allow_quotation AND max_excerpt_chars = 0)
    ),
    CONSTRAINT reference_sources_rights_check CHECK (char_length(rights_holder) <= 300),
    CONSTRAINT reference_sources_license_check CHECK (char_length(license_note) <= 2000),
    CONSTRAINT reference_sources_owner_check CHECK (char_length(owner_id) <= 100),
    CONSTRAINT reference_sources_status_check CHECK (status IN ('active', 'archived')),
    CONSTRAINT reference_sources_version_check CHECK (version >= 1),
    CONSTRAINT reference_sources_time_check CHECK (updated_at >= created_at)
);

-- One source can have several assets (formats, corrected uploads, editions).
-- Assets are metadata only; storage_key points at the object storage object.
CREATE TABLE reference_source_assets (
    id                TEXT        NOT NULL,
    source_id         TEXT        NOT NULL,
    storage_key       TEXT        NOT NULL,
    original_filename TEXT        NOT NULL,
    content_type      TEXT        NOT NULL,
    size_bytes        BIGINT      NOT NULL,
    checksum          TEXT        NOT NULL,
    status            TEXT        NOT NULL,
    uploaded_at       TIMESTAMPTZ NOT NULL,
    CONSTRAINT reference_source_assets_pkey PRIMARY KEY (id),
    CONSTRAINT reference_source_assets_source_fk FOREIGN KEY (source_id)
        REFERENCES reference_sources (id) ON DELETE CASCADE,
    CONSTRAINT reference_source_assets_source_checksum_uniq UNIQUE (source_id, checksum),
    CONSTRAINT reference_source_assets_id_check CHECK (char_length(id) BETWEEN 1 AND 100),
    CONSTRAINT reference_source_assets_storage_key_check CHECK (char_length(trim(storage_key)) BETWEEN 1 AND 1000),
    CONSTRAINT reference_source_assets_filename_check CHECK (char_length(trim(original_filename)) BETWEEN 1 AND 255),
    CONSTRAINT reference_source_assets_content_type_check CHECK (char_length(trim(content_type)) BETWEEN 1 AND 200),
    CONSTRAINT reference_source_assets_size_check CHECK (size_bytes >= 1),
    CONSTRAINT reference_source_assets_checksum_check CHECK (char_length(trim(checksum)) BETWEEN 1 AND 128),
    CONSTRAINT reference_source_assets_status_check CHECK (status IN ('active', 'superseded', 'quarantined'))
);

CREATE INDEX reference_source_assets_source_idx
    ON reference_source_assets (source_id, status);
