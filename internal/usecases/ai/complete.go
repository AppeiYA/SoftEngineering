// Package ai holds the shared AI foundation use case. It renders versioned
// prompts, checks the per-user daily quota, calls the LanguageModel port,
// maps provider errors to public errors, records usage and logs one
// structured record per call without message text or prompt text.
//
// The tutor and authoring capabilities call this package. They do not call a
// provider adapter directly.
package ai

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/seplatform/backend/internal/ai/prompts"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

// Quota is the per-user daily limit. A zero value means no limit.
type Quota struct {
	DailyRequests int
	DailyTokens   int
}

// Complete is the shared AI foundation use case.
type Complete struct {
	model    outbound.LanguageModel
	usage    outbound.AIUsageStore
	ids      outbound.IDGenerator
	clock    func() time.Time
	logger   outbound.Logger
	provider string
	modelID  string
	quota    Quota
}

var _ inbound.AICompletion = (*Complete)(nil)

// NewComplete builds the use case. model, usage, ids, clock and logger are
// required. provider and modelID are the configured defaults for a call
// without an explicit provider or model. quota is the per-user daily limit.
func NewComplete(
	model outbound.LanguageModel,
	usage outbound.AIUsageStore,
	ids outbound.IDGenerator,
	clock func() time.Time,
	logger outbound.Logger,
	provider string,
	modelID string,
	quota Quota,
) *Complete {
	return &Complete{
		model:    model,
		usage:    usage,
		ids:      ids,
		clock:    clock,
		logger:   logger,
		provider: strings.TrimSpace(provider),
		modelID:  strings.TrimSpace(modelID),
		quota:    quota,
	}
}

// Complete runs one chat completion:
//  1. validate the input and render the selected prompt version;
//  2. check the per-user quota for the current UTC day;
//  3. call the language model and map provider errors;
//  4. parse structured output when a JSON schema was requested;
//  5. record the usage event and write one structured log record.
//
// The log record holds identifiers, versions, latency, token counts and the
// outcome. It never holds student messages or rendered prompts.
func (u *Complete) Complete(ctx context.Context, in inbound.AICompletionInput) (inbound.AICompletionResult, error) {
	userID := strings.TrimSpace(in.UserID)
	if userID == "" {
		return inbound.AICompletionResult{}, customerrors.Unauthorized("authentication_required", "authentication is required")
	}
	purpose := strings.TrimSpace(in.Purpose)
	if purpose == "" {
		return inbound.AICompletionResult{}, customerrors.Invalid("ai_purpose_required", "an AI purpose is required")
	}
	provider := strings.TrimSpace(in.Provider)
	if provider == "" {
		provider = u.provider
	}
	modelID := strings.TrimSpace(in.Model)
	if modelID == "" {
		modelID = u.modelID
	}
	if u.model == nil || provider == "" || modelID == "" {
		return inbound.AICompletionResult{}, customerrors.Unavailable("ai_not_configured", "the language model provider and model are not configured")
	}

	messages, promptID, promptVersion, err := buildMessages(in)
	if err != nil {
		return inbound.AICompletionResult{}, err
	}

	now := u.clock().UTC()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	totals, err := u.usage.TotalsBetween(ctx, userID, dayStart, dayStart.Add(24*time.Hour))
	if err != nil {
		return inbound.AICompletionResult{}, customerrors.Wrap(err, customerrors.KindInternal, "ai_usage_load_failed", "the AI usage quota could not be checked")
	}
	if err := u.checkQuota(totals); err != nil {
		u.logCall(ctx, in, provider, modelID, promptID, promptVersion, 0, time.Time{}, "quota_exceeded", inbound.AITokenUsage{})
		return inbound.AICompletionResult{}, err
	}

	req := outbound.LanguageModelRequest{
		Provider:        provider,
		Model:           modelID,
		Messages:        messages,
		MaxOutputTokens: in.MaxOutputTokens,
	}
	if in.JSONSchema != nil {
		req.JSONSchema = &outbound.JSONSchema{Name: in.JSONSchema.Name, Schema: in.JSONSchema.Schema, Strict: in.JSONSchema.Strict}
	}
	for _, tool := range in.Tools {
		req.Tools = append(req.Tools, outbound.ToolDefinition{Name: tool.Name, Description: tool.Description, Parameters: tool.Parameters})
	}

	started := u.clock()
	resp, callErr := u.model.Complete(ctx, req)
	latency := u.clock().Sub(started)

	if callErr != nil {
		outcome, appErr := mapProviderError(callErr)
		u.recordUsage(ctx, in, provider, modelID, promptID, promptVersion, outcome, latency, outbound.TokenUsage{})
		u.logCall(ctx, in, provider, modelID, promptID, promptVersion, latency, started, outcome, inbound.AITokenUsage{})
		return inbound.AICompletionResult{}, appErr
	}

	usage := inbound.AITokenUsage{
		InputTokens:  resp.Usage.InputTokens,
		OutputTokens: resp.Usage.OutputTokens,
		TotalTokens:  resp.Usage.TotalTokens,
	}
	if usage.TotalTokens == 0 {
		usage.TotalTokens = usage.InputTokens + usage.OutputTokens
	}

	structured := resp.StructuredOutput
	if in.JSONSchema != nil {
		if len(structured) == 0 {
			trimmed := strings.TrimSpace(resp.Content)
			if !json.Valid([]byte(trimmed)) {
				outcome := outbound.AIOutcomeInvalidOutput
				u.recordUsage(ctx, in, provider, modelID, promptID, promptVersion, outcome, latency, resp.Usage)
				u.logCall(ctx, in, provider, modelID, promptID, promptVersion, latency, started, outcome, usage)
				return inbound.AICompletionResult{}, customerrors.Conflict("ai_invalid_output", "the model output did not match the requested format")
			}
			structured = []byte(trimmed)
		} else if !json.Valid(structured) {
			outcome := outbound.AIOutcomeInvalidOutput
			u.recordUsage(ctx, in, provider, modelID, promptID, promptVersion, outcome, latency, resp.Usage)
			u.logCall(ctx, in, provider, modelID, promptID, promptVersion, latency, started, outcome, usage)
			return inbound.AICompletionResult{}, customerrors.Conflict("ai_invalid_output", "the model output did not match the requested format")
		}
	}

	u.recordUsage(ctx, in, provider, modelID, promptID, promptVersion, outbound.AIOutcomeOK, latency, resp.Usage)
	u.logCall(ctx, in, provider, modelID, promptID, promptVersion, latency, started, outbound.AIOutcomeOK, usage)

	result := inbound.AICompletionResult{
		Content:          resp.Content,
		StructuredOutput: structured,
		FinishReason:     resp.FinishReason,
		Provider:         provider,
		Model:            modelID,
		PromptID:         promptID,
		PromptVersion:    promptVersion,
		Usage:            usage,
		LatencyMs:        latency.Milliseconds(),
	}
	for _, call := range resp.ToolCalls {
		result.ToolCalls = append(result.ToolCalls, inbound.AIToolCall{ID: call.ID, Name: call.Name, Arguments: call.Arguments})
	}
	return result, nil
}

// buildMessages renders the selected prompt and appends extra messages. A
// prompt without a version is refused, so every stored output can be traced
// to an exact prompt version.
func buildMessages(in inbound.AICompletionInput) ([]outbound.ChatMessage, string, int, error) {
	var messages []outbound.ChatMessage

	promptID := strings.TrimSpace(in.PromptID)
	promptVersion := in.PromptVersion
	if promptID != "" {
		if promptVersion < 1 {
			return nil, "", 0, customerrors.Invalid("ai_prompt_version_required", "a prompt version is required with a prompt id")
		}
		prompt, err := prompts.Get(promptID, promptVersion)
		if err != nil {
			return nil, "", 0, customerrors.Invalid("ai_prompt_unknown", "the prompt id and version are not registered")
		}
		system, user, err := prompts.Render(prompt, in.PromptVariables)
		if err != nil {
			return nil, "", 0, customerrors.Internal("ai_prompt_render_failed", "the prompt could not be rendered")
		}
		messages = append(messages,
			outbound.ChatMessage{Role: outbound.ChatRoleSystem, Content: system},
			outbound.ChatMessage{Role: outbound.ChatRoleUser, Content: user},
		)
	}

	for _, msg := range in.Messages {
		role := outbound.ChatRole(strings.TrimSpace(msg.Role))
		if role != outbound.ChatRoleSystem && role != outbound.ChatRoleUser && role != outbound.ChatRoleAssistant {
			return nil, "", 0, customerrors.Invalid("ai_message_role_invalid", "message role must be system, user or assistant")
		}
		if strings.TrimSpace(msg.Content) == "" {
			return nil, "", 0, customerrors.Invalid("ai_message_invalid", "message content must not be empty")
		}
		messages = append(messages, outbound.ChatMessage{Role: role, Content: msg.Content})
	}

	if len(messages) == 0 {
		return nil, "", 0, customerrors.Invalid("ai_messages_required", "a prompt or at least one message is required")
	}
	return messages, promptID, promptVersion, nil
}

func (u *Complete) checkQuota(totals outbound.AIUsageTotals) error {
	if u.quota.DailyRequests > 0 && totals.Requests >= int64(u.quota.DailyRequests) {
		return customerrors.Conflict("ai_quota_exceeded", "the daily AI request quota for this user is reached")
	}
	if u.quota.DailyTokens > 0 && totals.TotalTokens >= int64(u.quota.DailyTokens) {
		return customerrors.Conflict("ai_quota_exceeded", "the daily AI token quota for this user is reached")
	}
	return nil
}

// mapProviderError turns a provider sentinel into a stable outcome and a
// public error. It never falls back silently to another model or provider.
func mapProviderError(err error) (string, error) {
	switch {
	case errors.Is(err, outbound.ErrAITimeout):
		return outbound.AIOutcomeTimeout, customerrors.Wrap(err, customerrors.KindUnavailable, "ai_timeout", "the AI provider timed out")
	case errors.Is(err, outbound.ErrAIRateLimited):
		return outbound.AIOutcomeRateLimited, customerrors.Wrap(err, customerrors.KindUnavailable, "ai_rate_limited", "the AI provider rate limit is reached")
	case errors.Is(err, outbound.ErrAIUnavailable):
		return outbound.AIOutcomeProviderUnavailable, customerrors.Wrap(err, customerrors.KindUnavailable, "ai_unavailable", "the AI provider is not available")
	case errors.Is(err, outbound.ErrAIContentFiltered):
		return outbound.AIOutcomeContentFiltered, customerrors.Wrap(err, customerrors.KindConflict, "ai_content_filtered", "the AI provider refused this content")
	case errors.Is(err, outbound.ErrAIInvalidOutput):
		return outbound.AIOutcomeInvalidOutput, customerrors.Wrap(err, customerrors.KindConflict, "ai_invalid_output", "the AI provider returned an invalid answer")
	default:
		return outbound.AIOutcomeError, customerrors.Wrap(err, customerrors.KindInternal, "ai_provider_failed", "the AI call failed")
	}
}

func (u *Complete) recordUsage(
	ctx context.Context,
	in inbound.AICompletionInput,
	provider, modelID, promptID string,
	promptVersion int,
	outcome string,
	latency time.Duration,
	usage outbound.TokenUsage,
) {
	if u.usage == nil {
		return
	}
	id, err := u.ids.NewID(ctx)
	if err != nil {
		u.logger.Error(ctx, "ai usage id generation failed", "error", err.Error(), "request_id", in.RequestID, "user_id", in.UserID)
		return
	}
	record := outbound.AIUsageRecord{
		ID:             id,
		UserID:         strings.TrimSpace(in.UserID),
		RequestID:      in.RequestID,
		Purpose:        strings.TrimSpace(in.Purpose),
		LessonID:       in.LessonID,
		AuthoringRunID: in.AuthoringRunID,
		Provider:       provider,
		Model:          modelID,
		PromptID:       promptID,
		PromptVersion:  promptVersion,
		Outcome:        outcome,
		InputTokens:    usage.InputTokens,
		OutputTokens:   usage.OutputTokens,
		TotalTokens:    usage.TotalTokens,
		Latency:        latency,
		CreatedAt:      u.clock().UTC(),
	}
	if err := u.usage.Record(ctx, record); err != nil {
		u.logger.Error(ctx, "ai usage record failed", "error", err.Error(), "request_id", in.RequestID, "user_id", in.UserID)
	}
}

// logCall writes one structured record. It holds identifiers, versions,
// latency, token counts and outcome only.
func (u *Complete) logCall(
	ctx context.Context,
	in inbound.AICompletionInput,
	provider, modelID, promptID string,
	promptVersion int,
	latency time.Duration,
	started time.Time,
	outcome string,
	usage inbound.AITokenUsage,
) {
	if u.logger == nil {
		return
	}
	args := []any{
		"request_id", in.RequestID,
		"user_id", in.UserID,
		"purpose", in.Purpose,
		"lesson_id", in.LessonID,
		"authoring_run_id", in.AuthoringRunID,
		"provider", provider,
		"model", modelID,
		"prompt_id", promptID,
		"prompt_version", promptVersion,
		"latency_ms", latency.Milliseconds(),
		"input_tokens", usage.InputTokens,
		"output_tokens", usage.OutputTokens,
		"total_tokens", usage.TotalTokens,
		"outcome", outcome,
	}
	if started.IsZero() {
		args = append(args, "rejected_before_call", true)
	}
	u.logger.Info(ctx, "ai completion", args...)
}
