// Package jobworker runs background jobs from the provider-independent queue.
// It claims one job at a time, dispatches it to the handler registered for its
// type, and marks the job done or failed. Durability lives in the jobs table,
// not in this struct.
package jobworker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/seplatform/backend/internal/ports/outbound"
)

const (
	defaultWorkerLease = time.Minute
	defaultIdleWait    = 500 * time.Millisecond
)

// Handler processes one job type. Handle gets the stored payload and returns
// an error when the job failed.
type Handler struct {
	Type   string
	Handle func(ctx context.Context, payload []byte) error
}

// Worker claims jobs and sends each one to its handler.
type Worker struct {
	queue    outbound.JobQueue
	logger   outbound.Logger
	workerID string
	handlers map[string]func(ctx context.Context, payload []byte) error
	lease    time.Duration
	idleWait time.Duration
}

// NewWorker builds a worker. workerID identifies the lease owner; an empty
// value gets a stable default. Every handler type must be set and unique.
func NewWorker(queue outbound.JobQueue, logger outbound.Logger, workerID string, handlers ...Handler) (*Worker, error) {
	if queue == nil {
		return nil, errors.New("jobworker: queue is required")
	}
	if workerID == "" {
		workerID = "job-worker"
	}
	registry := make(map[string]func(ctx context.Context, payload []byte) error, len(handlers))
	for _, handler := range handlers {
		if handler.Type == "" || handler.Handle == nil {
			return nil, errors.New("jobworker: every handler needs a type and a handle function")
		}
		if _, exists := registry[handler.Type]; exists {
			return nil, fmt.Errorf("jobworker: handler for job type %q is registered twice", handler.Type)
		}
		registry[handler.Type] = handler.Handle
	}
	if len(registry) == 0 {
		return nil, errors.New("jobworker: at least one handler is required")
	}
	return &Worker{
		queue:    queue,
		logger:   logger,
		workerID: workerID,
		handlers: registry,
		lease:    defaultWorkerLease,
		idleWait: defaultIdleWait,
	}, nil
}

// RunOnce claims at most one job and processes it. It reports whether a job
// was claimed so callers can choose to wait before asking again. A failed job
// returns its cause.
func (w *Worker) RunOnce(ctx context.Context) (bool, error) {
	job, ok, err := w.queue.Claim(ctx, w.workerID, w.lease)
	if err != nil {
		return false, fmt.Errorf("claim job: %w", err)
	}
	if !ok {
		return false, nil
	}
	handle, exists := w.handlers[job.Type]
	if !exists {
		return true, w.fail(ctx, job.ID, fmt.Errorf("unknown job type %q", job.Type))
	}
	if err := handle(ctx, job.Payload); err != nil {
		return true, w.fail(ctx, job.ID, fmt.Errorf("process job %q: %w", job.ID, err))
	}
	if err := w.queue.Complete(ctx, job.ID); err != nil {
		return true, fmt.Errorf("complete job %q: %w", job.ID, err)
	}
	return true, nil
}

// Run keeps claiming jobs until the context is cancelled.
func (w *Worker) Run(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return nil
		}
		processed, err := w.RunOnce(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			w.logError(ctx, "background job failed", "error", err)
		}
		if processed {
			continue
		}
		timer := time.NewTimer(w.idleWait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
	}
}

func (w *Worker) fail(ctx context.Context, jobID string, cause error) error {
	if err := w.queue.Fail(ctx, jobID, cause.Error()); err != nil {
		return errors.Join(cause, fmt.Errorf("fail job %q: %w", jobID, err))
	}
	return cause
}

func (w *Worker) logError(ctx context.Context, msg string, args ...any) {
	if w.logger != nil {
		w.logger.Error(ctx, msg, args...)
	}
}
