-- A chapter has no identity outside its course, so the primary key starts with
-- the course id. The unique constraint on (course_id, position) stops two
-- chapters from taking the same place in one course.
CREATE TABLE course_chapters (
    course_id  TEXT        NOT NULL,
    id         TEXT        NOT NULL,
    title      TEXT        NOT NULL,
    position   INTEGER     NOT NULL,
    status     TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT course_chapters_pkey           PRIMARY KEY (course_id, id),
    CONSTRAINT course_chapters_course_fk      FOREIGN KEY (course_id)
        REFERENCES courses (id) ON DELETE CASCADE,
    CONSTRAINT course_chapters_position_uniq  UNIQUE (course_id, position),
    CONSTRAINT course_chapters_id_check       CHECK (char_length(id) BETWEEN 1 AND 100),
    CONSTRAINT course_chapters_status_check   CHECK (status IN ('draft', 'published')),
    CONSTRAINT course_chapters_title_check    CHECK (char_length(title) BETWEEN 1 AND 200),
    CONSTRAINT course_chapters_position_check CHECK (position >= 1),
    CONSTRAINT course_chapters_time_check     CHECK (updated_at >= created_at)
);
