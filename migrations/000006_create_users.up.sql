-- Users are the internal identity of a person. A provider subject maps to one
-- internal user ID, so all other data uses the internal ID and stays stable
-- when the authentication provider changes.
CREATE TABLE users (
    id           TEXT        NOT NULL,
    provider     TEXT        NOT NULL,
    subject      TEXT        NOT NULL,
    email        TEXT        NOT NULL DEFAULT '',
    display_name TEXT        NOT NULL DEFAULT '',
    status       TEXT        NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL,
    CONSTRAINT users_pkey          PRIMARY KEY (id),
    CONSTRAINT users_provider_subject_uniq UNIQUE (provider, subject),
    CONSTRAINT users_id_check      CHECK (char_length(id) BETWEEN 1 AND 100),
    CONSTRAINT users_provider_check CHECK (char_length(provider) BETWEEN 1 AND 100),
    CONSTRAINT users_subject_check CHECK (char_length(subject) BETWEEN 1 AND 255),
    CONSTRAINT users_email_check   CHECK (char_length(email) <= 320),
    CONSTRAINT users_display_name_check CHECK (char_length(display_name) <= 200),
    CONSTRAINT users_status_check  CHECK (status IN ('active', 'disabled')),
    CONSTRAINT users_time_check    CHECK (updated_at >= created_at)
);

-- Roles are stored per user, so a role can be revoked without a new token.
-- One user may hold more than one role.
CREATE TABLE user_roles (
    user_id TEXT NOT NULL,
    role    TEXT NOT NULL,
    CONSTRAINT user_roles_pkey PRIMARY KEY (user_id, role),
    CONSTRAINT user_roles_user_fk FOREIGN KEY (user_id)
        REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT user_roles_role_check CHECK (role IN ('student', 'author', 'admin'))
);

-- Courses belong to the author who created them. Existing rows have no owner
-- (NULL) and are not visible on the author path. New rows always have an
-- owner that references an internal user.
ALTER TABLE courses ADD COLUMN owner_id TEXT;

ALTER TABLE courses
    ADD CONSTRAINT courses_owner_fk FOREIGN KEY (owner_id)
        REFERENCES users (id) ON DELETE RESTRICT;

ALTER TABLE courses
    ADD CONSTRAINT courses_owner_check
        CHECK (owner_id IS NULL OR char_length(owner_id) BETWEEN 1 AND 100);

CREATE INDEX courses_owner_idx ON courses (owner_id);
