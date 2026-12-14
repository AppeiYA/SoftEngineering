package outbound

import (
	"context"
	"time"
)

// Job is a queue item waiting to be processed.
type Job struct {
	ID       string
	Type     string
	Payload  []byte
	Attempts int
}

// JobQueue is a provider-independent background queue. The first adapter can
// use a PostgreSQL table; a later adapter can use an external queue.
type JobQueue interface {
	Enqueue(ctx context.Context, jobType string, payload []byte, idempotencyKey string) (string, error)
	Claim(ctx context.Context, workerID string, lease time.Duration) (Job, bool, error)
	Complete(ctx context.Context, jobID string) error
	Fail(ctx context.Context, jobID string, reason string) error
}
