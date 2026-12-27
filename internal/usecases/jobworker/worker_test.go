package jobworker_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/usecases/jobworker"
)

type fakeQueue struct {
	jobs      []outbound.Job
	claimErr  error
	completed []string
	failed    map[string]string
}

func newFakeQueue(jobs ...outbound.Job) *fakeQueue {
	return &fakeQueue{jobs: jobs, failed: make(map[string]string)}
}

func (q *fakeQueue) Enqueue(context.Context, string, []byte, string) (string, error) {
	return "", errors.New("not used")
}

func (q *fakeQueue) Claim(context.Context, string, time.Duration) (outbound.Job, bool, error) {
	if q.claimErr != nil {
		return outbound.Job{}, false, q.claimErr
	}
	if len(q.jobs) == 0 {
		return outbound.Job{}, false, nil
	}
	job := q.jobs[0]
	q.jobs = q.jobs[1:]
	return job, true, nil
}

func (q *fakeQueue) Complete(_ context.Context, jobID string) error {
	q.completed = append(q.completed, jobID)
	return nil
}

func (q *fakeQueue) Fail(_ context.Context, jobID string, reason string) error {
	q.failed[jobID] = reason
	return nil
}

func TestWorkerDispatchesByJobType(t *testing.T) {
	queue := newFakeQueue(
		outbound.Job{ID: "job-1", Type: "first", Payload: []byte("one")},
		outbound.Job{ID: "job-2", Type: "second", Payload: []byte("two")},
	)
	var calls []string
	worker, err := jobworker.NewWorker(queue, nil, "worker-1",
		jobworker.Handler{Type: "first", Handle: func(_ context.Context, payload []byte) error {
			calls = append(calls, "first:"+string(payload))
			return nil
		}},
		jobworker.Handler{Type: "second", Handle: func(_ context.Context, payload []byte) error {
			calls = append(calls, "second:"+string(payload))
			return nil
		}},
	)
	if err != nil {
		t.Fatalf("new worker: %v", err)
	}

	for i := 0; i < 2; i++ {
		processed, err := worker.RunOnce(context.Background())
		if err != nil || !processed {
			t.Fatalf("run once %d: processed=%v err=%v", i, processed, err)
		}
	}
	if strings.Join(calls, ",") != "first:one,second:two" {
		t.Fatalf("calls = %v", calls)
	}
	if strings.Join(queue.completed, ",") != "job-1,job-2" {
		t.Fatalf("completed = %v", queue.completed)
	}
}

func TestWorkerFailsUnknownTypeAndHandlerError(t *testing.T) {
	queue := newFakeQueue(
		outbound.Job{ID: "job-1", Type: "unknown"},
		outbound.Job{ID: "job-2", Type: "known"},
	)
	worker, err := jobworker.NewWorker(queue, nil, "worker-1",
		jobworker.Handler{Type: "known", Handle: func(context.Context, []byte) error {
			return errors.New("handler exploded")
		}},
	)
	if err != nil {
		t.Fatalf("new worker: %v", err)
	}

	processed, err := worker.RunOnce(context.Background())
	if !processed || err == nil {
		t.Fatalf("unknown type: processed=%v err=%v", processed, err)
	}
	if !strings.Contains(queue.failed["job-1"], "unknown job type") {
		t.Fatalf("failed = %v", queue.failed)
	}

	processed, err = worker.RunOnce(context.Background())
	if !processed || err == nil {
		t.Fatalf("handler error: processed=%v err=%v", processed, err)
	}
	if !strings.Contains(queue.failed["job-2"], "handler exploded") {
		t.Fatalf("failed = %v", queue.failed)
	}
}

func TestNewWorkerRefusesBadHandlers(t *testing.T) {
	queue := newFakeQueue()
	if _, err := jobworker.NewWorker(queue, nil, ""); err == nil {
		t.Fatal("expected an error for no handlers")
	}
	if _, err := jobworker.NewWorker(queue, nil, "", jobworker.Handler{Type: "a"}); err == nil {
		t.Fatal("expected an error for a handler without a function")
	}
	handler := jobworker.Handler{Type: "a", Handle: func(context.Context, []byte) error { return nil }}
	if _, err := jobworker.NewWorker(queue, nil, "", handler, handler); err == nil {
		t.Fatal("expected an error for a duplicate handler")
	}
}

func TestWorkerIdleAndClaimError(t *testing.T) {
	queue := newFakeQueue()
	worker, err := jobworker.NewWorker(queue, nil, "",
		jobworker.Handler{Type: "a", Handle: func(context.Context, []byte) error { return nil }},
	)
	if err != nil {
		t.Fatalf("new worker: %v", err)
	}
	processed, err := worker.RunOnce(context.Background())
	if processed || err != nil {
		t.Fatalf("idle: processed=%v err=%v", processed, err)
	}

	queue.claimErr = fmt.Errorf("database down")
	processed, err = worker.RunOnce(context.Background())
	if processed || err == nil || !strings.Contains(err.Error(), "database down") {
		t.Fatalf("claim error: processed=%v err=%v", processed, err)
	}
}
