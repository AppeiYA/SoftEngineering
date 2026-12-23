package ai_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
	aiuc "github.com/seplatform/backend/internal/usecases/ai"
)

var base = time.Date(2026, time.December, 12, 10, 0, 0, 0, time.UTC)

type fakeModel struct {
	resp    outbound.LanguageModelResponse
	err     error
	lastReq outbound.LanguageModelRequest
	calls   int
	delay   time.Duration
	now     *time.Time
}

func (m *fakeModel) Complete(ctx context.Context, req outbound.LanguageModelRequest) (outbound.LanguageModelResponse, error) {
	m.calls++
	m.lastReq = req
	if m.delay > 0 && m.now != nil {
		*m.now = m.now.Add(m.delay)
	}
	if m.err != nil {
		return outbound.LanguageModelResponse{}, m.err
	}
	return m.resp, nil
}

func (m *fakeModel) Stream(context.Context, outbound.LanguageModelRequest) (outbound.LanguageModelStream, error) {
	return nil, errors.New("not used")
}

type fakeUsageStore struct {
	totals    outbound.AIUsageTotals
	records   []outbound.AIUsageRecord
	totalErr  error
	recordErr error
	lastFrom  time.Time
	lastTo    time.Time
}

func (s *fakeUsageStore) Record(_ context.Context, r outbound.AIUsageRecord) error {
	if s.recordErr != nil {
		return s.recordErr
	}
	s.records = append(s.records, r)
	return nil
}

func (s *fakeUsageStore) TotalsBetween(_ context.Context, _ string, from, to time.Time) (outbound.AIUsageTotals, error) {
	s.lastFrom, s.lastTo = from, to
	if s.totalErr != nil {
		return outbound.AIUsageTotals{}, s.totalErr
	}
	return s.totals, nil
}

type fakeIDs struct{ n int }

func (g *fakeIDs) NewID(context.Context) (string, error) {
	g.n++
	return fmt.Sprintf("usage-%d", g.n), nil
}

type logEntry struct {
	msg  string
	args []any
}

type fakeLogger struct {
	entries []logEntry
}

func (l *fakeLogger) Debug(context.Context, string, ...any) {}
func (l *fakeLogger) Info(_ context.Context, msg string, args ...any) {
	l.entries = append(l.entries, logEntry{msg: msg, args: args})
}
func (l *fakeLogger) Warn(context.Context, string, ...any)  {}
func (l *fakeLogger) Error(context.Context, string, ...any) {}

func wantKind(t *testing.T, err error, kind customerrors.Kind) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error of kind %s, got nil", kind)
	}
	if got := customerrors.KindOf(err); got != kind {
		t.Fatalf("kind = %s, want %s (error: %v)", got, kind, err)
	}
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with code %s, got nil", code)
	}
	if got := customerrors.CodeOf(err); got != code {
		t.Fatalf("code = %s, want %s (error: %v)", got, code, err)
	}
}

func newTestUsecase(model *fakeModel, usage *fakeUsageStore, logger *fakeLogger, quota aiuc.Quota) *aiuc.Complete {
	return aiuc.NewComplete(model, usage, &fakeIDs{}, func() time.Time { return base }, logger, "test-provider", "test-model", quota)
}

func TestCompleteRendersPromptAndRecordsUsage(t *testing.T) {
	model := &fakeModel{resp: outbound.LanguageModelResponse{
		Content:      "Use small interfaces.",
		FinishReason: "stop",
		Usage:        outbound.TokenUsage{InputTokens: 20, OutputTokens: 4, TotalTokens: 24},
	}}
	usage := &fakeUsageStore{}
	logger := &fakeLogger{}
	uc := newTestUsecase(model, usage, logger, aiuc.Quota{})

	res, err := uc.Complete(context.Background(), inbound.AICompletionInput{
		UserID: "user-1", RequestID: "req-1", Purpose: "lesson_tutor", LessonID: "lesson-1",
		PromptID: "lesson_tutor_explain", PromptVersion: 1,
		PromptVariables: map[string]string{
			"lesson_title": "Interfaces", "lesson_content": "Methods only.", "student_question": "Why?",
		},
	})
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if res.Provider != "test-provider" || res.Model != "test-model" || res.PromptID != "lesson_tutor_explain" || res.PromptVersion != 1 {
		t.Fatalf("result versions = %+v, want provider/model/prompt versions recorded", res)
	}
	if res.Content != "Use small interfaces." || res.Usage.TotalTokens != 24 {
		t.Fatalf("result = %+v, want content and usage", res)
	}
	if model.calls != 1 || len(model.lastReq.Messages) != 2 {
		t.Fatalf("model calls = %d, messages = %d, want 1 call with system and user", model.calls, len(model.lastReq.Messages))
	}
	if model.lastReq.Messages[0].Role != outbound.ChatRoleSystem {
		t.Fatalf("first role = %q, want system", model.lastReq.Messages[0].Role)
	}
	if len(usage.records) != 1 {
		t.Fatalf("usage records = %d, want 1", len(usage.records))
	}
	rec := usage.records[0]
	if rec.UserID != "user-1" || rec.Purpose != "lesson_tutor" || rec.LessonID != "lesson-1" || rec.Provider != "test-provider" || rec.Model != "test-model" {
		t.Fatalf("usage record = %+v, want call context", rec)
	}
	if rec.PromptID != "lesson_tutor_explain" || rec.PromptVersion != 1 || rec.Outcome != outbound.AIOutcomeOK || rec.TotalTokens != 24 {
		t.Fatalf("usage record = %+v, want prompt version, ok outcome and tokens", rec)
	}
	// Quota window is the UTC day around the clock value.
	if !usage.lastFrom.Equal(time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)) || !usage.lastTo.Equal(time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("quota window = %s..%s, want the UTC day", usage.lastFrom, usage.lastTo)
	}
	if len(logger.entries) != 1 {
		t.Fatalf("log entries = %d, want 1", len(logger.entries))
	}
	entry := logger.entries[0]
	joined := fmt.Sprint(entry.args...)
	for _, want := range []string{"req-1", "user-1", "lesson-1", "test-provider", "test-model", "lesson_tutor_explain", "outcome", "ok", "24"} {
		if !contains(joined, want) {
			t.Fatalf("log args %q do not contain %q", joined, want)
		}
	}
	// The log must not contain prompt or message text.
	for _, forbidden := range []string{"Methods only.", "Why?", "small interfaces"} {
		if contains(joined, forbidden) {
			t.Fatalf("log args %q must not contain message text %q", joined, forbidden)
		}
	}
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestCompleteRequiresPromptVersion(t *testing.T) {
	model := &fakeModel{}
	uc := newTestUsecase(model, &fakeUsageStore{}, &fakeLogger{}, aiuc.Quota{})

	_, err := uc.Complete(context.Background(), inbound.AICompletionInput{
		UserID: "user-1", Purpose: "lesson_tutor", PromptID: "lesson_tutor_explain",
	})
	wantKind(t, err, customerrors.KindInvalid)
	wantCode(t, err, "ai_prompt_version_required")
	if model.calls != 0 {
		t.Fatalf("model calls = %d, want 0", model.calls)
	}
}

func TestCompleteRejectsUnknownPrompt(t *testing.T) {
	uc := newTestUsecase(&fakeModel{}, &fakeUsageStore{}, &fakeLogger{}, aiuc.Quota{})
	_, err := uc.Complete(context.Background(), inbound.AICompletionInput{
		UserID: "user-1", Purpose: "lesson_tutor", PromptID: "missing", PromptVersion: 1,
	})
	wantKind(t, err, customerrors.KindInvalid)
	wantCode(t, err, "ai_prompt_unknown")
}

func TestCompleteRejectsOverQuota(t *testing.T) {
	model := &fakeModel{}
	usage := &fakeUsageStore{totals: outbound.AIUsageTotals{Requests: 10, TotalTokens: 100}}
	uc := newTestUsecase(model, usage, &fakeLogger{}, aiuc.Quota{DailyRequests: 10, DailyTokens: 1000})

	_, err := uc.Complete(context.Background(), inbound.AICompletionInput{
		UserID: "user-1", Purpose: "lesson_tutor",
		Messages: []inbound.AIChatMessage{{Role: "user", Content: "hi"}},
	})
	wantKind(t, err, customerrors.KindConflict)
	wantCode(t, err, "ai_quota_exceeded")
	if model.calls != 0 {
		t.Fatalf("model calls = %d, want 0 over quota", model.calls)
	}
	if len(usage.records) != 0 {
		t.Fatalf("usage records = %d, want 0 over quota", len(usage.records))
	}
}

func TestCompleteTokenQuota(t *testing.T) {
	model := &fakeModel{}
	usage := &fakeUsageStore{totals: outbound.AIUsageTotals{Requests: 1, TotalTokens: 5000}}
	uc := newTestUsecase(model, usage, &fakeLogger{}, aiuc.Quota{DailyRequests: 100, DailyTokens: 5000})

	_, err := uc.Complete(context.Background(), inbound.AICompletionInput{
		UserID: "user-1", Purpose: "lesson_tutor",
		Messages: []inbound.AIChatMessage{{Role: "user", Content: "hi"}},
	})
	wantCode(t, err, "ai_quota_exceeded")
	if model.calls != 0 {
		t.Fatalf("model calls = %d, want 0", model.calls)
	}
}

func TestCompleteMapsProviderErrorsAndRecordsOutcome(t *testing.T) {
	cases := []struct {
		name        string
		providerErr error
		wantKind    customerrors.Kind
		wantCode    string
		wantOutcome string
	}{
		{name: "timeout", providerErr: outbound.ErrAITimeout, wantKind: customerrors.KindUnavailable, wantCode: "ai_timeout", wantOutcome: outbound.AIOutcomeTimeout},
		{name: "rate limit", providerErr: outbound.ErrAIRateLimited, wantKind: customerrors.KindUnavailable, wantCode: "ai_rate_limited", wantOutcome: outbound.AIOutcomeRateLimited},
		{name: "outage", providerErr: outbound.ErrAIUnavailable, wantKind: customerrors.KindUnavailable, wantCode: "ai_unavailable", wantOutcome: outbound.AIOutcomeProviderUnavailable},
		{name: "content filter", providerErr: outbound.ErrAIContentFiltered, wantKind: customerrors.KindConflict, wantCode: "ai_content_filtered", wantOutcome: outbound.AIOutcomeContentFiltered},
		{name: "invalid output", providerErr: outbound.ErrAIInvalidOutput, wantKind: customerrors.KindConflict, wantCode: "ai_invalid_output", wantOutcome: outbound.AIOutcomeInvalidOutput},
		{name: "other", providerErr: errors.New("socket closed"), wantKind: customerrors.KindInternal, wantCode: "ai_provider_failed", wantOutcome: outbound.AIOutcomeError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model := &fakeModel{err: tc.providerErr}
			usage := &fakeUsageStore{}
			uc := newTestUsecase(model, usage, &fakeLogger{}, aiuc.Quota{})

			_, err := uc.Complete(context.Background(), inbound.AICompletionInput{
				UserID: "user-1", RequestID: "req-1", Purpose: "lesson_authoring",
				Messages: []inbound.AIChatMessage{{Role: "user", Content: "hi"}},
			})
			wantKind(t, err, tc.wantKind)
			wantCode(t, err, tc.wantCode)
			if !errors.Is(err, tc.providerErr) && tc.name != "other" {
				t.Fatalf("error %v does not keep the provider sentinel %v", err, tc.providerErr)
			}
			if len(usage.records) != 1 {
				t.Fatalf("usage records = %d, want 1 recorded failure", len(usage.records))
			}
			if usage.records[0].Outcome != tc.wantOutcome {
				t.Fatalf("outcome = %q, want %q", usage.records[0].Outcome, tc.wantOutcome)
			}
		})
	}
}

func TestCompleteStructuredOutputValidAndInvalid(t *testing.T) {
	t.Run("content is valid JSON", func(t *testing.T) {
		model := &fakeModel{resp: outbound.LanguageModelResponse{Content: `{"score": 8}`}}
		uc := newTestUsecase(model, &fakeUsageStore{}, &fakeLogger{}, aiuc.Quota{})
		res, err := uc.Complete(context.Background(), inbound.AICompletionInput{
			UserID: "user-1", Purpose: "exercise_grading",
			Messages:   []inbound.AIChatMessage{{Role: "user", Content: "grade"}},
			JSONSchema: &inbound.AIJSONSchema{Name: "grade", Schema: []byte(`{"type":"object"}`)},
		})
		if err != nil {
			t.Fatalf("complete: %v", err)
		}
		if string(res.StructuredOutput) != `{"score": 8}` {
			t.Fatalf("structured output = %q, want the JSON content", res.StructuredOutput)
		}
	})

	t.Run("content is not valid JSON", func(t *testing.T) {
		model := &fakeModel{resp: outbound.LanguageModelResponse{Content: "not json"}}
		usage := &fakeUsageStore{}
		uc := newTestUsecase(model, usage, &fakeLogger{}, aiuc.Quota{})
		_, err := uc.Complete(context.Background(), inbound.AICompletionInput{
			UserID: "user-1", Purpose: "exercise_grading",
			Messages:   []inbound.AIChatMessage{{Role: "user", Content: "grade"}},
			JSONSchema: &inbound.AIJSONSchema{Name: "grade", Schema: []byte(`{"type":"object"}`)},
		})
		wantKind(t, err, customerrors.KindConflict)
		wantCode(t, err, "ai_invalid_output")
		if len(usage.records) != 1 || usage.records[0].Outcome != outbound.AIOutcomeInvalidOutput {
			t.Fatalf("usage records = %+v, want one invalid_output record", usage.records)
		}
	})
}

func TestCompleteFailsWhenAIIsNotConfigured(t *testing.T) {
	uc := aiuc.NewComplete(&fakeModel{}, &fakeUsageStore{}, &fakeIDs{}, func() time.Time { return base }, &fakeLogger{}, "", "", aiuc.Quota{})
	_, err := uc.Complete(context.Background(), inbound.AICompletionInput{
		UserID: "user-1", Purpose: "lesson_tutor",
		Messages: []inbound.AIChatMessage{{Role: "user", Content: "hi"}},
	})
	wantKind(t, err, customerrors.KindUnavailable)
	wantCode(t, err, "ai_not_configured")
}

func TestCompleteRequiresUserAndPurpose(t *testing.T) {
	uc := newTestUsecase(&fakeModel{}, &fakeUsageStore{}, &fakeLogger{}, aiuc.Quota{})

	_, err := uc.Complete(context.Background(), inbound.AICompletionInput{Purpose: "lesson_tutor"})
	wantKind(t, err, customerrors.KindUnauthorized)
	wantCode(t, err, "authentication_required")

	_, err = uc.Complete(context.Background(), inbound.AICompletionInput{UserID: "user-1"})
	wantKind(t, err, customerrors.KindInvalid)
	wantCode(t, err, "ai_purpose_required")
}

func TestCompleteFailsWhenUsageRecordFails(t *testing.T) {
	model := &fakeModel{resp: outbound.LanguageModelResponse{Content: "answer", Usage: outbound.TokenUsage{TotalTokens: 3}}}
	usage := &fakeUsageStore{totalErr: errors.New("database is down")}
	uc := newTestUsecase(model, usage, &fakeLogger{}, aiuc.Quota{})

	_, err := uc.Complete(context.Background(), inbound.AICompletionInput{
		UserID: "user-1", Purpose: "lesson_tutor",
		Messages: []inbound.AIChatMessage{{Role: "user", Content: "hi"}},
	})
	wantCode(t, err, "ai_usage_load_failed")
	if model.calls != 0 {
		t.Fatalf("model calls = %d, want 0 when quota cannot be checked", model.calls)
	}
}
