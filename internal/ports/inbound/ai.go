package inbound

import "context"

// The models in this file are the input and output of the shared AI
// foundation use case. They are plain data. The tutor and the authoring
// capability call the same port with their own purpose and prompt.

// AIChatMessage is one extra conversation message after the rendered prompt.
type AIChatMessage struct {
	Role    string
	Content string
}

// AIJSONSchema asks for structured output that follows a JSON schema.
type AIJSONSchema struct {
	Name   string
	Schema []byte
	Strict bool
}

// AIToolDefinition describes one tool the model may call.
type AIToolDefinition struct {
	Name        string
	Description string
	Parameters  []byte
}

// AICompletionInput is one metered language-model call. Provider and model
// are optional: an empty value uses the configured default. PromptID and
// PromptVersion select a registered prompt; the caller passes its variables.
type AICompletionInput struct {
	UserID          string
	RequestID       string
	Purpose         string
	LessonID        string
	AuthoringRunID  string
	Provider        string
	Model           string
	PromptID        string
	PromptVersion   int
	PromptVariables map[string]string
	Messages        []AIChatMessage
	JSONSchema      *AIJSONSchema
	Tools           []AIToolDefinition
	MaxOutputTokens int
}

// AIToolCall is one tool call that the model asked for.
type AIToolCall struct {
	ID        string
	Name      string
	Arguments []byte
}

// AITokenUsage is the token count of one call.
type AITokenUsage struct {
	InputTokens  int
	OutputTokens int
	TotalTokens  int
}

// AICompletionResult is the result of one metered call. It records the
// provider, model, prompt ID and prompt version that produced it.
type AICompletionResult struct {
	Content          string
	StructuredOutput []byte
	ToolCalls        []AIToolCall
	FinishReason     string
	Provider         string
	Model            string
	PromptID         string
	PromptVersion    int
	Usage            AITokenUsage
	LatencyMs        int64
}

// AICompletion is the shared AI foundation port. Both the AI tutor and AI
// authoring call it; they never call a provider adapter directly.
type AICompletion interface {
	Complete(ctx context.Context, in AICompletionInput) (AICompletionResult, error)
}
