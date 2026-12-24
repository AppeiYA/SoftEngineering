package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/seplatform/backend/internal/ports/outbound"
)

// AIUsageRepository is the PostgreSQL implementation of
// outbound.AIUsageStore. It records one row per language-model call and sums
// the rows of one user in one time window.
type AIUsageRepository struct {
	db DB
}

var _ outbound.AIUsageStore = (*AIUsageRepository)(nil)

// NewAIUsageRepository builds the adapter around a database handle.
func NewAIUsageRepository(db DB) *AIUsageRepository {
	return &AIUsageRepository{db: db}
}

const insertAIUsageSQL = `
INSERT INTO ai_usage_events (
    id, user_id, request_id, purpose, lesson_id, authoring_run_id,
    provider, model, prompt_id, prompt_version, outcome,
    input_tokens, output_tokens, total_tokens, latency_ms, created_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`

const sumAIUsageSQL = `
SELECT count(*), COALESCE(sum(input_tokens), 0), COALESCE(sum(output_tokens), 0), COALESCE(sum(total_tokens), 0)
  FROM ai_usage_events
 WHERE user_id = $1 AND created_at >= $2 AND created_at < $3`

// Record inserts one usage event.
func (r *AIUsageRepository) Record(ctx context.Context, record outbound.AIUsageRecord) error {
	return r.writeTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insertAIUsageSQL,
			record.ID,
			record.UserID,
			record.RequestID,
			record.Purpose,
			record.LessonID,
			record.AuthoringRunID,
			record.Provider,
			record.Model,
			record.PromptID,
			record.PromptVersion,
			record.Outcome,
			record.InputTokens,
			record.OutputTokens,
			record.TotalTokens,
			record.Latency.Milliseconds(),
			record.CreatedAt,
		)
		if err != nil {
			return fmt.Errorf("postgres: insert ai usage event %q: %w", record.ID, err)
		}
		return nil
	})
}

// TotalsBetween sums the events of one user in the half-open window [from, to).
func (r *AIUsageRepository) TotalsBetween(ctx context.Context, userID string, from, to time.Time) (outbound.AIUsageTotals, error) {
	var totals outbound.AIUsageTotals

	err := readTx(ctx, r.db, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, sumAIUsageSQL, userID, from, to).Scan(
			&totals.Requests,
			&totals.InputTokens,
			&totals.OutputTokens,
			&totals.TotalTokens,
		)
	})
	if err != nil {
		return outbound.AIUsageTotals{}, fmt.Errorf("postgres: sum ai usage of user %q: %w", userID, err)
	}
	return totals, nil
}

func (r *AIUsageRepository) writeTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("postgres: begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("postgres: commit transaction: %w", err)
	}
	return nil
}
