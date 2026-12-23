package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/seplatform/backend/internal/adapters/outbound/postgres"
	"github.com/seplatform/backend/internal/ports/outbound"
)

func TestAIUsageRepositoryRecordAndTotals(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	repo := postgres.NewAIUsageRepository(pool)

	dayStart := time.Date(2026, time.December, 12, 0, 0, 0, 0, time.UTC)
	dayEnd := dayStart.Add(24 * time.Hour)

	events := []outbound.AIUsageRecord{
		{
			ID: "usage-1", UserID: testOwnerID, RequestID: "req-1", Purpose: "lesson_tutor", LessonID: "lesson-1",
			Provider: "test-provider", Model: "test-model", PromptID: "lesson_tutor_explain", PromptVersion: 1,
			Outcome: outbound.AIOutcomeOK, InputTokens: 100, OutputTokens: 20, TotalTokens: 120,
			Latency: 1500 * time.Millisecond, CreatedAt: testBase,
		},
		{
			ID: "usage-2", UserID: testOwnerID, RequestID: "req-2", Purpose: "lesson_tutor",
			Provider: "test-provider", Model: "test-model", Outcome: outbound.AIOutcomeTimeout,
			CreatedAt: testBase.Add(time.Hour),
		},
		{
			ID: "usage-3", UserID: testOwnerID, RequestID: "req-3", Purpose: "lesson_authoring", AuthoringRunID: "run-1",
			Provider: "test-provider", Model: "test-model", Outcome: outbound.AIOutcomeOK,
			InputTokens: 10, OutputTokens: 5, TotalTokens: 15, CreatedAt: dayEnd,
		},
	}
	for _, event := range events {
		if err := repo.Record(ctx, event); err != nil {
			t.Fatalf("record %s: %v", event.ID, err)
		}
	}

	totals, err := repo.TotalsBetween(ctx, testOwnerID, dayStart, dayEnd)
	if err != nil {
		t.Fatalf("totals: %v", err)
	}
	if totals.Requests != 2 || totals.InputTokens != 100 || totals.OutputTokens != 20 || totals.TotalTokens != 120 {
		t.Fatalf("totals = %+v, want 2 requests and 100/20/120 tokens for the day", totals)
	}

	nextDay, err := repo.TotalsBetween(ctx, testOwnerID, dayEnd, dayEnd.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("next day totals: %v", err)
	}
	if nextDay.Requests != 1 || nextDay.TotalTokens != 15 {
		t.Fatalf("next day totals = %+v, want 1 request and 15 tokens", nextDay)
	}

	empty, err := repo.TotalsBetween(ctx, "other-user", dayStart, dayEnd)
	if err != nil {
		t.Fatalf("empty totals: %v", err)
	}
	if empty != (outbound.AIUsageTotals{}) {
		t.Fatalf("other user totals = %+v, want zero", empty)
	}
}

func TestAIUsageRepositoryRejectsUnknownUser(t *testing.T) {
	pool := newTestPool(t)
	repo := postgres.NewAIUsageRepository(pool)

	err := repo.Record(context.Background(), outbound.AIUsageRecord{
		ID: "usage-ghost", UserID: "ghost-user", Purpose: "lesson_tutor", Provider: "p", Model: "m",
		Outcome: outbound.AIOutcomeOK, CreatedAt: testBase,
	})
	if err == nil {
		t.Fatal("expected the user foreign key to reject an unknown user")
	}
}
