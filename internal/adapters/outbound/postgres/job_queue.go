package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/seplatform/backend/internal/ports/outbound"
)

// PostgresJobQueue is the first JobQueue adapter. It uses a jobs table and
// FOR UPDATE SKIP LOCKED, which is enough for a single worker deployment and
// can later be replaced without changing callers.
type PostgresJobQueue struct {
	db          DB
	maxAttempts int
}

var _ outbound.JobQueue = (*PostgresJobQueue)(nil)

// NewPostgresJobQueue builds the adapter. maxAttempts is the number of tries
// before a failed job is parked as failed.
func NewPostgresJobQueue(db DB, maxAttempts int) *PostgresJobQueue {
	if maxAttempts < 1 {
		maxAttempts = 5
	}
	return &PostgresJobQueue{db: db, maxAttempts: maxAttempts}
}

const enqueueJobSQL = `
INSERT INTO jobs (id, type, payload, status, available_at, idempotency_key)
VALUES (gen_random_uuid()::text, $1, $2, 'pending', now(), $3)
ON CONFLICT (idempotency_key) DO NOTHING
RETURNING id`

const existingJobSQL = `SELECT id FROM jobs WHERE idempotency_key = $1`

const claimJobSQL = `
UPDATE jobs
   SET status = 'running',
       attempts = attempts + 1,
       locked_by = $1,
       locked_until = now() + $2,
       updated_at = now()
 WHERE id = (
       SELECT id
         FROM jobs
        WHERE (status = 'pending' AND available_at <= now())
           OR (status = 'running' AND locked_until < now())
        ORDER BY available_at, created_at
        LIMIT 1
        FOR UPDATE SKIP LOCKED
       )
RETURNING id, type, payload, attempts`

const completeJobSQL = `
UPDATE jobs
   SET status = 'succeeded',
       locked_by = '',
       locked_until = NULL,
       last_error = '',
       updated_at = now()
 WHERE id = $1`

const failJobSQL = `
UPDATE jobs
   SET status = CASE WHEN attempts >= $2 THEN 'failed' ELSE 'pending' END,
       available_at = CASE
           WHEN attempts >= $2 THEN available_at
           ELSE now() + make_interval(secs => LEAST(attempts * attempts, 300))
       END,
       locked_by = '',
       locked_until = NULL,
       last_error = $3,
       updated_at = now()
 WHERE id = $1`

// Enqueue inserts a job unless the idempotency key already exists.
func (q *PostgresJobQueue) Enqueue(ctx context.Context, jobType string, payload []byte, idempotencyKey string) (string, error) {
	if jobType == "" {
		return "", errors.New("postgres: job type must be set")
	}
	if idempotencyKey == "" {
		return "", errors.New("postgres: job idempotency key must be set")
	}
	tx, err := q.db.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("postgres: begin enqueue job: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var id string
	err = tx.QueryRow(ctx, enqueueJobSQL, jobType, payload, idempotencyKey).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		if err := tx.QueryRow(ctx, existingJobSQL, idempotencyKey).Scan(&id); err != nil {
			return "", fmt.Errorf("postgres: read existing job %q: %w", idempotencyKey, err)
		}
	} else if err != nil {
		return "", fmt.Errorf("postgres: enqueue job %q: %w", jobType, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("postgres: commit enqueue job: %w", err)
	}
	return id, nil
}

// Claim takes one available job and leases it to workerID.
func (q *PostgresJobQueue) Claim(ctx context.Context, workerID string, lease time.Duration) (outbound.Job, bool, error) {
	if workerID == "" {
		return outbound.Job{}, false, errors.New("postgres: worker id must be set")
	}
	if lease <= 0 {
		lease = time.Minute
	}
	tx, err := q.db.Begin(ctx)
	if err != nil {
		return outbound.Job{}, false, fmt.Errorf("postgres: begin claim job: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var job outbound.Job
	err = tx.QueryRow(ctx, claimJobSQL, workerID, lease).Scan(&job.ID, &job.Type, &job.Payload, &job.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		if err := tx.Commit(ctx); err != nil {
			return outbound.Job{}, false, fmt.Errorf("postgres: commit empty claim: %w", err)
		}
		return outbound.Job{}, false, nil
	}
	if err != nil {
		return outbound.Job{}, false, fmt.Errorf("postgres: claim job: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return outbound.Job{}, false, fmt.Errorf("postgres: commit claim: %w", err)
	}
	return job, true, nil
}

// Complete marks a job as done.
func (q *PostgresJobQueue) Complete(ctx context.Context, jobID string) error {
	tx, err := q.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("postgres: begin complete job: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, completeJobSQL, jobID); err != nil {
		return fmt.Errorf("postgres: complete job %q: %w", jobID, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("postgres: commit complete job: %w", err)
	}
	return nil
}

// Fail records a failure and either retries or parks the job as failed.
func (q *PostgresJobQueue) Fail(ctx context.Context, jobID string, reason string) error {
	tx, err := q.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("postgres: begin fail job: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, failJobSQL, jobID, q.maxAttempts, reason); err != nil {
		return fmt.Errorf("postgres: fail job %q: %w", jobID, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("postgres: commit fail job: %w", err)
	}
	return nil
}
