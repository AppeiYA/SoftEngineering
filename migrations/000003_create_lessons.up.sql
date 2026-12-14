-- Lessons are the aggregate root. course_id is persistence-only and is used to
-- anchor the lesson to its chapter without deleting lessons when a chapter is
-- removed.
CREATE TABLE lessons (
    id                        TEXT        NOT NULL,
    course_id                 TEXT        NOT NULL,
    chapter_id                TEXT        NOT NULL,
    position                  INTEGER     NOT NULL,
    current_published_version INTEGER     NULL,
    version                   BIGINT      NOT NULL DEFAULT 1,
    created_at                TIMESTAMPTZ NOT NULL,
    updated_at                TIMESTAMPTZ NOT NULL,
    CONSTRAINT lessons_pkey PRIMARY KEY (id),
    CONSTRAINT lessons_chapter_fk FOREIGN KEY (course_id, chapter_id)
        REFERENCES course_chapters (course_id, id) ON DELETE RESTRICT,
    CONSTRAINT lessons_chapter_position_uniq UNIQUE (course_id, chapter_id, position),
    CONSTRAINT lessons_id_check CHECK (char_length(id) BETWEEN 1 AND 100),
    CONSTRAINT lessons_course_id_check CHECK (char_length(course_id) BETWEEN 1 AND 100),
    CONSTRAINT lessons_chapter_id_check CHECK (char_length(chapter_id) BETWEEN 1 AND 100),
    CONSTRAINT lessons_position_check CHECK (position >= 1),
    CONSTRAINT lessons_current_published_version_check CHECK (current_published_version IS NULL OR current_published_version >= 1),
    CONSTRAINT lessons_version_check CHECK (version >= 1),
    CONSTRAINT lessons_time_check CHECK (updated_at >= created_at)
);

CREATE TABLE lesson_versions (
    lesson_id        TEXT        NOT NULL,
    version_number   INTEGER     NOT NULL,
    title            TEXT        NOT NULL,
    introduction     TEXT        NOT NULL DEFAULT '',
    status           TEXT        NOT NULL,
    rejection_reason TEXT        NOT NULL DEFAULT '',
    created_at       TIMESTAMPTZ NOT NULL,
    updated_at       TIMESTAMPTZ NOT NULL,
    CONSTRAINT lesson_versions_pkey PRIMARY KEY (lesson_id, version_number),
    CONSTRAINT lesson_versions_lesson_fk FOREIGN KEY (lesson_id)
        REFERENCES lessons (id) ON DELETE CASCADE,
    CONSTRAINT lesson_versions_number_check CHECK (version_number >= 1),
    CONSTRAINT lesson_versions_title_check CHECK (char_length(title) BETWEEN 1 AND 200),
    CONSTRAINT lesson_versions_intro_check CHECK (char_length(introduction) <= 20000),
    CONSTRAINT lesson_versions_status_check CHECK (status IN ('draft', 'in_review', 'approved', 'rejected', 'published')),
    CONSTRAINT lesson_versions_rejection_reason_check CHECK (char_length(rejection_reason) <= 1000),
    CONSTRAINT lesson_versions_rejection_reason_state_check CHECK (
        (status = 'rejected' AND char_length(trim(rejection_reason)) > 0)
        OR (status <> 'rejected' AND rejection_reason = '')
    ),
    CONSTRAINT lesson_versions_time_check CHECK (updated_at >= created_at)
);

-- The lesson points to its current published version. Deferred so the full
-- aggregate can be replaced transactionally.
ALTER TABLE lessons
    ADD CONSTRAINT lessons_current_published_version_fk
    FOREIGN KEY (id, current_published_version)
    REFERENCES lesson_versions (lesson_id, version_number)
    DEFERRABLE INITIALLY DEFERRED;

-- Only one non-published candidate version may exist per lesson.
CREATE UNIQUE INDEX lesson_versions_one_active_candidate_idx
    ON lesson_versions (lesson_id)
    WHERE status <> 'published';

CREATE TABLE learning_objectives (
    lesson_id       TEXT    NOT NULL,
    version_number  INTEGER NOT NULL,
    id              TEXT    NOT NULL,
    description     TEXT    NOT NULL,
    cognitive_level TEXT    NOT NULL,
    position        INTEGER NOT NULL,
    CONSTRAINT learning_objectives_pkey PRIMARY KEY (lesson_id, version_number, id),
    CONSTRAINT learning_objectives_version_fk FOREIGN KEY (lesson_id, version_number)
        REFERENCES lesson_versions (lesson_id, version_number) ON DELETE CASCADE,
    CONSTRAINT learning_objectives_position_uniq UNIQUE (lesson_id, version_number, position),
    CONSTRAINT learning_objectives_id_check CHECK (char_length(id) BETWEEN 1 AND 100),
    CONSTRAINT learning_objectives_description_check CHECK (char_length(description) BETWEEN 1 AND 2000),
    CONSTRAINT learning_objectives_level_check CHECK (cognitive_level IN ('remember', 'understand', 'apply', 'analyze', 'evaluate', 'create')),
    CONSTRAINT learning_objectives_position_check CHECK (position >= 1)
);

CREATE TABLE lesson_sections (
    lesson_id      TEXT    NOT NULL,
    version_number INTEGER NOT NULL,
    id             TEXT    NOT NULL,
    title          TEXT    NOT NULL,
    position       INTEGER NOT NULL,
    CONSTRAINT lesson_sections_pkey PRIMARY KEY (lesson_id, version_number, id),
    CONSTRAINT lesson_sections_version_fk FOREIGN KEY (lesson_id, version_number)
        REFERENCES lesson_versions (lesson_id, version_number) ON DELETE CASCADE,
    CONSTRAINT lesson_sections_position_uniq UNIQUE (lesson_id, version_number, position),
    CONSTRAINT lesson_sections_id_check CHECK (char_length(id) BETWEEN 1 AND 100),
    CONSTRAINT lesson_sections_title_check CHECK (char_length(title) BETWEEN 1 AND 200),
    CONSTRAINT lesson_sections_position_check CHECK (position >= 1)
);

CREATE TABLE content_blocks (
    lesson_id         TEXT    NOT NULL,
    version_number    INTEGER NOT NULL,
    section_id        TEXT    NOT NULL,
    id                TEXT    NOT NULL,
    block_type        TEXT    NOT NULL,
    content           TEXT    NOT NULL,
    position          INTEGER NOT NULL,
    metadata_language TEXT    NOT NULL DEFAULT '',
    metadata_caption  TEXT    NOT NULL DEFAULT '',
    metadata_alt_text TEXT    NOT NULL DEFAULT '',
    metadata_format   TEXT    NOT NULL DEFAULT '',
    CONSTRAINT content_blocks_pkey PRIMARY KEY (lesson_id, version_number, id),
    CONSTRAINT content_blocks_section_fk FOREIGN KEY (lesson_id, version_number, section_id)
        REFERENCES lesson_sections (lesson_id, version_number, id) ON DELETE CASCADE,
    CONSTRAINT content_blocks_position_uniq UNIQUE (lesson_id, version_number, section_id, position),
    CONSTRAINT content_blocks_id_check CHECK (char_length(id) BETWEEN 1 AND 100),
    CONSTRAINT content_blocks_type_check CHECK (block_type IN ('text', 'example', 'callout', 'diagram', 'image', 'code', 'comparison', 'reflection', 'exercise', 'summary')),
    CONSTRAINT content_blocks_content_check CHECK (char_length(trim(content)) > 0 AND char_length(content) <= 20000),
    CONSTRAINT content_blocks_position_check CHECK (position >= 1),
    CONSTRAINT content_blocks_diagram_format_check CHECK (block_type <> 'diagram' OR metadata_format = 'mermaid'),
    CONSTRAINT content_blocks_code_language_check CHECK (block_type <> 'code' OR char_length(trim(metadata_language)) > 0),
    CONSTRAINT content_blocks_image_alt_text_check CHECK (block_type <> 'image' OR char_length(trim(metadata_alt_text)) > 0)
);
