package sourceextraction

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
)

const (
	defaultWorkerLease = time.Minute
	defaultIdleWait    = 500 * time.Millisecond
)

// Worker claims jobs from the queue, dispatches extraction jobs to the process
// use case and completes or fails the claimed job. It is deliberately small:
// durability lives in the jobs table, not in this struct.
type Worker struct {
	queue     outbound.JobQueue
	processor inbound.SourceExtractionProcessor
	logger    outbound.Logger
	workerID  string
	lease     time.Duration
	idleWait  time.Duration
}

// NewWorker builds a worker. workerID identifies the lease owner; an empty
// value gets a stable default.
func NewWorker(queue outbound.JobQueue, processor inbound.SourceExtractionProcessor, logger outbound.Logger, workerID string) *Worker {
	if workerID == "" {
		workerID = "source-extraction-worker"
	}
	return &Worker{
		queue:     queue,
		processor: processor,
		logger:    logger,
		workerID:  workerID,
		lease:     defaultWorkerLease,
		idleWait:  defaultIdleWait,
	}
}

// RunOnce claims at most one job and processes it. It reports whether a job was
// claimed so callers can choose to wait before asking again.
func (w *Worker) RunOnce(ctx context.Context) (bool, error) {
	job, ok, err := w.queue.Claim(ctx, w.workerID, w.lease)
	if err != nil {
		return false, fmt.Errorf("claim extraction job: %w", err)
	}
	if !ok {
		return false, nil
	}
	if job.Type != ExtractionJobType {
		return true, w.fail(ctx, job.ID, fmt.Errorf("unknown job type %q", job.Type))
	}
	extractionID, err := decodeExtractionJob(job.Payload)
	if err != nil {
		return true, w.fail(ctx, job.ID, fmt.Errorf("decode extraction job %q: %w", job.ID, err))
	}
	if extractionID == "" {
		return true, w.fail(ctx, job.ID, errors.New("extraction job has no extraction id"))
	}
	if _, err := w.processor.Process(ctx, inbound.ProcessSourceExtractionInput{ExtractionID: extractionID}); err != nil {
		return true, w.fail(ctx, job.ID, fmt.Errorf("process extraction %q: %w", extractionID, err))
	}
	if err := w.queue.Complete(ctx, job.ID); err != nil {
		return true, fmt.Errorf("complete extraction job %q: %w", job.ID, err)
	}
	return true, nil
}

// Run keeps claiming jobs until the context is cancelled. Idle polls wait a
// short, fixed interval; this is a development worker, not a scheduler.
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
			w.logError(ctx, "source extraction job failed", "error", err)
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
