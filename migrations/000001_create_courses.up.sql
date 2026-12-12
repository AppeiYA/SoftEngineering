-- Courses are the aggregate root. Chapters live in their own table and point
-- back here.
CREATE TABLE courses (
    id         TEXT        NOT NULL,
    title      TEXT        NOT NULL,
    summary    TEXT        NOT NULL DEFAULT '',
    status     TEXT        NOT NULL,
    version    BIGINT      NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT courses_pkey          PRIMARY KEY (id),
    CONSTRAINT courses_id_check      CHECK (char_length(id) BETWEEN 1 AND 100),
    CONSTRAINT courses_status_check  CHECK (status IN ('draft', 'published')),
    CONSTRAINT courses_title_check   CHECK (char_length(title) BETWEEN 1 AND 200),
    CONSTRAINT courses_summary_check CHECK (char_length(summary) <= 2000),
    CONSTRAINT courses_version_check CHECK (version >= 1),
    CONSTRAINT courses_time_check    CHECK (updated_at >= created_at)
);
