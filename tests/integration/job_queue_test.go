package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/seplatform/backend/internal/adapters/outbound/postgres"
)

func TestPostgresJobQueueEnqueueIdempotency(t *testing.T) {
	pool := newTestPool(t)
	queue := postgres.NewPostgresJobQueue(pool, 5)
	ctx := context.Background()

	first, err := queue.Enqueue(ctx, "source_extraction", []byte(`{"extraction_id":"ext-1"}`), "source_extraction:ext-1")
	if err != nil {
		t.Fatalf("first enqueue: %v", err)
	}
	second, err := queue.Enqueue(ctx, "source_extraction", []byte(`{"extraction_id":"ext-2"}`), "source_extraction:ext-1")
	if err != nil {
		t.Fatalf("second enqueue: %v", err)
	}
	if first != second {
		t.Fatalf("idempotency failed: %s != %s", first, second)
	}
	other, err := queue.Enqueue(ctx, "source_extraction", []byte(`{}`), "source_extraction:ext-2")
	if err != nil {
		t.Fatalf("other enqueue: %v", err)
	}
	if other == first {
		t.Fatalf("different keys must make different jobs")
	}

	job, ok, err := queue.Claim(ctx, "worker-1", time.Minute)
	if err != nil || !ok {
		t.Fatalf("claim: ok=%v err=%v", ok, err)
	}
	if job.ID != first || job.Type != "source_extraction" || job.Attempts != 1 {
		t.Fatalf("job = %+v", job)
	}
	if string(job.Payload) != `{"extraction_id":"ext-1"}` {
		t.Fatalf("payload = %s", job.Payload)
	}
}

func TestPostgresJobQueueClaimEmpty(t *testing.T) {
	pool := newTestPool(t)
	queue := postgres.NewPostgresJobQueue(pool, 5)
	job, ok, err := queue.Claim(context.Background(), "worker-1", time.Minute)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if ok || job.ID != "" {
		t.Fatalf("expected no job, got %+v", job)
	}
}

func TestPostgresJobQueueComplete(t *testing.T) {
	pool := newTestPool(t)
	queue := postgres.NewPostgresJobQueue(pool, 5)
	ctx := context.Background()

	id, err := queue.Enqueue(ctx, "source_extraction", []byte(`{}`), "job-key")
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	job, ok, err := queue.Claim(ctx, "worker-1", time.Minute)
	if err != nil || !ok || job.ID != id {
		t.Fatalf("claim: job=%+v ok=%v err=%v", job, ok, err)
	}
	if err := queue.Complete(ctx, job.ID); err != nil {
		t.Fatalf("complete: %v", err)
	}
	if _, ok, err := queue.Claim(ctx, "worker-1", time.Minute); err != nil || ok {
		t.Fatalf("completed job was claimed again: ok=%v err=%v", ok, err)
	}

	var status string
	if err := pool.QueryRow(ctx, "SELECT status FROM jobs WHERE id = $1", id).Scan(&status); err != nil {
		t.Fatalf("read status: %v", err)
	}
	if status != "succeeded" {
		t.Fatalf("status = %s", status)
	}
}

func TestPostgresJobQueueFailParksAfterMaxAttempts(t *testing.T) {
	pool := newTestPool(t)
	queue := postgres.NewPostgresJobQueue(pool, 1)
	ctx := context.Background()

	id, err := queue.Enqueue(ctx, "source_extraction", []byte(`{}`), "job-key")
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	job, ok, err := queue.Claim(ctx, "worker-1", time.Minute)
	if err != nil || !ok {
		t.Fatalf("claim: ok=%v err=%v", ok, err)
	}
	if err := queue.Fail(ctx, job.ID, "boom"); err != nil {
		t.Fatalf("fail: %v", err)
	}
	if _, ok, err := queue.Claim(ctx, "worker-1", time.Minute); err != nil || ok {
		t.Fatalf("parked job was claimed again: ok=%v err=%v", ok, err)
	}

	var status, lastError string
	if err := pool.QueryRow(ctx, "SELECT status, last_error FROM jobs WHERE id = $1", id).Scan(&status, &lastError); err != nil {
		t.Fatalf("read job: %v", err)
	}
	if status != "failed" || lastError != "boom" {
		t.Fatalf("status=%s last_error=%q", status, lastError)
	}
}

func TestPostgresJobQueueRetriesUntilMaxAttempts(t *testing.T) {
	pool := newTestPool(t)
	queue := postgres.NewPostgresJobQueue(pool, 2)
	ctx := context.Background()

	id, err := queue.Enqueue(ctx, "source_extraction", []byte(`{}`), "job-key")
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	job, ok, err := queue.Claim(ctx, "worker-1", time.Minute)
	if err != nil || !ok {
		t.Fatalf("claim 1: ok=%v err=%v", ok, err)
	}
	if err := queue.Fail(ctx, job.ID, "first failure"); err != nil {
		t.Fatalf("fail 1: %v", err)
	}

	// The retry backoff is positive; make the job available now for the test.
	if _, err := pool.Exec(ctx, "UPDATE jobs SET available_at = now() WHERE id = $1", id); err != nil {
		t.Fatalf("make available: %v", err)
	}
	job, ok, err = queue.Claim(ctx, "worker-1", time.Minute)
	if err != nil || !ok {
		t.Fatalf("claim 2: ok=%v err=%v", ok, err)
	}
	if job.Attempts != 2 {
		t.Fatalf("attempts = %d, want 2", job.Attempts)
	}
	if err := queue.Fail(ctx, job.ID, "second failure"); err != nil {
		t.Fatalf("fail 2: %v", err)
	}
	if _, ok, err := queue.Claim(ctx, "worker-2", time.Minute); err != nil || ok {
		t.Fatalf("exhausted job was claimed again: ok=%v err=%v", ok, err)
	}
}

func TestPostgresJobQueueReclaimsExpiredLease(t *testing.T) {
	pool := newTestPool(t)
	queue := postgres.NewPostgresJobQueue(pool, 5)
	ctx := context.Background()

	id, err := queue.Enqueue(ctx, "source_extraction", []byte(`{}`), "job-key")
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	first, ok, err := queue.Claim(ctx, "worker-1", time.Minute)
	if err != nil || !ok {
		t.Fatalf("claim 1: ok=%v err=%v", ok, err)
	}
	if _, err := pool.Exec(ctx, "UPDATE jobs SET locked_until = now() - interval '1 second' WHERE id = $1", id); err != nil {
		t.Fatalf("expire lease: %v", err)
	}
	second, ok, err := queue.Claim(ctx, "worker-2", time.Minute)
	if err != nil || !ok {
		t.Fatalf("claim 2: ok=%v err=%v", ok, err)
	}
	if second.ID != first.ID || second.Attempts != 2 {
		t.Fatalf("second claim = %+v", second)
	}
}
