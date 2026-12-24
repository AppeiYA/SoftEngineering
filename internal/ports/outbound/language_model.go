package outbound

import (
	"context"
	"errors"
	"time"
)

// Language-model error sentinels. Provider adapters return one of these, and
// the application layer maps them to public errors:
//   - timeout, rate limit and provider outage -> unavailable;
//   - content filter and invalid model output -> conflict, never a silent
//     fallback.
var (
	ErrAITimeout         = errors.New("language model request timed out")
	ErrAIRateLimited     = errors.New("language model rate limit reached")
	ErrAIUnavailable     = errors.New("language model provider is unavailable")
	ErrAIContentFiltered = errors.New("language model refused the content")
	ErrAIInvalidOutput   = errors.New("language model output is not valid")
)

// ChatRole is the role of one message sent to a language model.
type ChatRole string

const (
	ChatRoleSystem    ChatRole = "system"
	ChatRoleUser      ChatRole = "user"
	ChatRoleAssistant ChatRole = "assistant"
)

// ChatMessage is one message in a chat completion request.
type ChatMessage struct {
	Role    ChatRole
	Content string
}

// JSONSchema asks the model for structured output that follows a JSON schema.
type JSONSchema struct {
	Name   string
	Schema []byte
	Strict bool
}

// ToolDefinition describes one tool the model may call.
type ToolDefinition struct {
	Name        string
	Description string
	Parameters  []byte
}

// LanguageModelRequest is one chat completion call. Provider and model are
// parameters of the call, never package globals, so one process can serve
// several models.
type LanguageModelRequest struct {
	Provider        string
	Model           string
	Messages        []ChatMessage
	JSONSchema      *JSONSchema
	Tools           []ToolDefinition
	MaxOutputTokens int
}

// ToolCall is one tool call that the model asked for.
type ToolCall struct {
	ID        string
	Name      string
	Arguments []byte
}

// TokenUsage is the token count of one call.
type TokenUsage struct {
	InputTokens  int
	OutputTokens int
	TotalTokens  int
}

// LanguageModelResponse is the result of one chat completion.
type LanguageModelResponse struct {
	Content          string
	StructuredOutput []byte
	ToolCalls        []ToolCall
	FinishReason     string
	Usage            TokenUsage
}

// StreamChunk is one piece of a streaming response.
type StreamChunk struct {
	Delta        string
	ToolCall     *ToolCall
	FinishReason string
	Usage        *TokenUsage
}

// LanguageModelStream reads chunks from a streaming completion. Recv returns
// io.EOF after the last chunk. The caller must Close the stream.
type LanguageModelStream interface {
	Recv(ctx context.Context) (StreamChunk, error)
	Close() error
}

// LanguageModel is the provider-independent language-model port. Both the AI
// tutor and AI authoring call it through the AI foundation use case. Provider
// SDK types stay behind the adapter.
type LanguageModel interface {
	Complete(ctx context.Context, req LanguageModelRequest) (LanguageModelResponse, error)
	Stream(ctx context.Context, req LanguageModelRequest) (LanguageModelStream, error)
}

// AI usage outcomes stored in ai_usage_events.
const (
	AIOutcomeOK                  = "ok"
	AIOutcomeTimeout             = "timeout"
	AIOutcomeRateLimited         = "rate_limited"
	AIOutcomeProviderUnavailable = "provider_unavailable"
	AIOutcomeContentFiltered     = "content_filtered"
	AIOutcomeInvalidOutput       = "invalid_output"
	AIOutcomeError               = "error"
)

// AIUsageRecord is one metered language-model call. It holds no message text
// and no model output.
type AIUsageRecord struct {
	ID             string
	UserID         string
	RequestID      string
	Purpose        string
	LessonID       string
	AuthoringRunID string
	Provider       string
	Model          string
	PromptID       string
	PromptVersion  int
	Outcome        string
	InputTokens    int
	OutputTokens   int
	TotalTokens    int
	Latency        time.Duration
	CreatedAt      time.Time
}

// AIUsageTotals is the sum of metered calls in one time window.
type AIUsageTotals struct {
	Requests     int64
	InputTokens  int64
	OutputTokens int64
	TotalTokens  int64
}

// AIUsageStore persists usage events and answers quota queries. The quota
// check itself is applied per user and per UTC day in the application layer.
type AIUsageStore interface {
	Record(ctx context.Context, record AIUsageRecord) error
	TotalsBetween(ctx context.Context, userID string, from, to time.Time) (AIUsageTotals, error)
}
