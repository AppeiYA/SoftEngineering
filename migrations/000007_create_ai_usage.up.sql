-- One row per language-model call. The table is the usage meter for student
-- quotas and the audit trail for provider, model and prompt versions. It
-- stores no message text and no model output.
CREATE TABLE ai_usage_events (
    id               TEXT        NOT NULL,
    user_id          TEXT        NOT NULL,
    request_id       TEXT        NOT NULL DEFAULT '',
    purpose          TEXT        NOT NULL,
    lesson_id        TEXT        NOT NULL DEFAULT '',
    authoring_run_id TEXT        NOT NULL DEFAULT '',
    provider         TEXT        NOT NULL,
    model            TEXT        NOT NULL,
    prompt_id        TEXT        NOT NULL DEFAULT '',
    prompt_version   INTEGER     NOT NULL DEFAULT 0,
    outcome          TEXT        NOT NULL,
    input_tokens     INTEGER     NOT NULL DEFAULT 0,
    output_tokens    INTEGER     NOT NULL DEFAULT 0,
    total_tokens     INTEGER     NOT NULL DEFAULT 0,
    latency_ms       BIGINT      NOT NULL DEFAULT 0,
    created_at       TIMESTAMPTZ NOT NULL,
    CONSTRAINT ai_usage_events_pkey PRIMARY KEY (id),
    CONSTRAINT ai_usage_events_user_fk FOREIGN KEY (user_id)
        REFERENCES users (id) ON DELETE RESTRICT,
    CONSTRAINT ai_usage_events_id_check CHECK (char_length(id) BETWEEN 1 AND 100),
    CONSTRAINT ai_usage_events_user_check CHECK (char_length(user_id) BETWEEN 1 AND 100),
    CONSTRAINT ai_usage_events_purpose_check CHECK (char_length(trim(purpose)) BETWEEN 1 AND 100),
    CONSTRAINT ai_usage_events_provider_check CHECK (char_length(trim(provider)) BETWEEN 1 AND 100),
    CONSTRAINT ai_usage_events_model_check CHECK (char_length(trim(model)) BETWEEN 1 AND 200),
    CONSTRAINT ai_usage_events_prompt_check CHECK (char_length(prompt_id) <= 100),
    CONSTRAINT ai_usage_events_prompt_version_check CHECK (prompt_version >= 0),
    CONSTRAINT ai_usage_events_outcome_check CHECK (outcome IN ('ok', 'timeout', 'rate_limited', 'provider_unavailable', 'content_filtered', 'invalid_output', 'error')),
    CONSTRAINT ai_usage_events_input_tokens_check CHECK (input_tokens >= 0),
    CONSTRAINT ai_usage_events_output_tokens_check CHECK (output_tokens >= 0),
    CONSTRAINT ai_usage_events_total_tokens_check CHECK (total_tokens >= 0),
    CONSTRAINT ai_usage_events_latency_check CHECK (latency_ms >= 0)
);

-- Quota checks read the rows of one user for one UTC day.
CREATE INDEX ai_usage_events_user_time_idx ON ai_usage_events (user_id, created_at);
