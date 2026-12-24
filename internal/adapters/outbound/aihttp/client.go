// Package aihttp is a provider-neutral adapter for an HTTP chat-completions
// API (the OpenAI-compatible request and response shape). No vendor SDK is
// used. The endpoint, API key, provider name and model come from options and
// from each request.
package aihttp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/seplatform/backend/internal/ports/outbound"
)

// ProviderName is stored as the provider value of a usage record when the
// caller sets no provider explicitly.
const ProviderName = "openai-compatible"

// Options configures the client.
type Options struct {
	// BaseURL is the API root, for example https://api.example.com/v1.
	// The client posts to BaseURL + "/chat/completions".
	BaseURL string
	// APIKey is sent as a Bearer token when it is not empty.
	APIKey string
	// Timeout is the per-request timeout. Zero uses 30 seconds.
	Timeout time.Duration
	// HTTPClient replaces the default client in tests.
	HTTPClient *http.Client
}

// Client is the outbound.LanguageModel implementation.
type Client struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

var _ outbound.LanguageModel = (*Client)(nil)

// NewClient builds the adapter. BaseURL is required.
func NewClient(opts Options) (*Client, error) {
	base := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if base == "" {
		return nil, errors.New("aihttp: base URL is required")
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: timeout}
	}
	return &Client{baseURL: base, apiKey: strings.TrimSpace(opts.APIKey), http: httpClient}, nil
}

type wireMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type wireResponseFormat struct {
	Type       string         `json:"type"`
	JSONSchema *wireJSONField `json:"json_schema,omitempty"`
}

type wireJSONField struct {
	Name   string          `json:"name"`
	Schema json.RawMessage `json:"schema"`
	Strict bool            `json:"strict,omitempty"`
}

type wireFunction struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
}

type wireTool struct {
	Type     string       `json:"type"`
	Function wireFunction `json:"function"`
}

type chatRequest struct {
	Model          string              `json:"model"`
	Messages       []wireMessage       `json:"messages"`
	MaxTokens      int                 `json:"max_tokens,omitempty"`
	Stream         bool                `json:"stream,omitempty"`
	ResponseFormat *wireResponseFormat `json:"response_format,omitempty"`
	Tools          []wireTool          `json:"tools,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func buildRequest(req outbound.LanguageModelRequest, stream bool) (chatRequest, error) {
	if strings.TrimSpace(req.Model) == "" {
		return chatRequest{}, outbound.ErrAIInvalidOutput
	}
	out := chatRequest{
		Model:     req.Model,
		Messages:  make([]wireMessage, 0, len(req.Messages)),
		MaxTokens: req.MaxOutputTokens,
		Stream:    stream,
	}
	for _, msg := range req.Messages {
		out.Messages = append(out.Messages, wireMessage{Role: string(msg.Role), Content: msg.Content})
	}
	if req.JSONSchema != nil {
		schema := req.JSONSchema.Schema
		if !json.Valid(schema) {
			return chatRequest{}, outbound.ErrAIInvalidOutput
		}
		out.ResponseFormat = &wireResponseFormat{
			Type: "json_schema",
			JSONSchema: &wireJSONField{
				Name:   req.JSONSchema.Name,
				Schema: json.RawMessage(schema),
				Strict: req.JSONSchema.Strict,
			},
		}
	}
	for _, tool := range req.Tools {
		out.Tools = append(out.Tools, wireTool{
			Type: "function",
			Function: wireFunction{
				Name:        tool.Name,
				Description: tool.Description,
				Parameters:  json.RawMessage(tool.Parameters),
			},
		})
	}
	return out, nil
}

// Complete sends one non-streaming chat completion request and maps the
// answer or the provider failure to the port sentinels.
func (c *Client) Complete(ctx context.Context, req outbound.LanguageModelRequest) (outbound.LanguageModelResponse, error) {
	payload, err := buildRequest(req, false)
	if err != nil {
		return outbound.LanguageModelResponse{}, err
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return outbound.LanguageModelResponse{}, outbound.ErrAIInvalidOutput
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return outbound.LanguageModelResponse{}, fmt.Errorf("%w: %v", outbound.ErrAIUnavailable, err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return outbound.LanguageModelResponse{}, mapTransportError(err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return outbound.LanguageModelResponse{}, mapTransportError(err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return outbound.LanguageModelResponse{}, mapStatusError(resp.StatusCode, raw)
	}

	var decoded chatResponse
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return outbound.LanguageModelResponse{}, fmt.Errorf("%w: response is not JSON", outbound.ErrAIInvalidOutput)
	}
	if decoded.Error != nil {
		return outbound.LanguageModelResponse{}, mapProviderCode(decoded.Error.Code, decoded.Error.Message)
	}
	if len(decoded.Choices) == 0 {
		return outbound.LanguageModelResponse{}, fmt.Errorf("%w: response has no choices", outbound.ErrAIInvalidOutput)
	}

	choice := decoded.Choices[0]
	if choice.FinishReason == "content_filter" {
		return outbound.LanguageModelResponse{}, outbound.ErrAIContentFiltered
	}

	out := outbound.LanguageModelResponse{
		Content:      choice.Message.Content,
		FinishReason: choice.FinishReason,
		Usage: outbound.TokenUsage{
			InputTokens:  decoded.Usage.PromptTokens,
			OutputTokens: decoded.Usage.CompletionTokens,
			TotalTokens:  decoded.Usage.TotalTokens,
		},
	}
	if out.Usage.TotalTokens == 0 {
		out.Usage.TotalTokens = out.Usage.InputTokens + out.Usage.OutputTokens
	}
	for _, call := range choice.Message.ToolCalls {
		out.ToolCalls = append(out.ToolCalls, outbound.ToolCall{
			ID:        call.ID,
			Name:      call.Function.Name,
			Arguments: []byte(call.Function.Arguments),
		})
	}
	return out, nil
}

func mapTransportError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%w: %v", outbound.ErrAITimeout, err)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return fmt.Errorf("%w: %v", outbound.ErrAITimeout, err)
	}
	if errors.Is(err, context.Canceled) {
		return fmt.Errorf("%w: %v", outbound.ErrAIUnavailable, err)
	}
	return fmt.Errorf("%w: %v", outbound.ErrAIUnavailable, err)
}

func mapStatusError(status int, raw []byte) error {
	var decoded chatResponse
	_ = json.Unmarshal(raw, &decoded)
	if decoded.Error != nil {
		switch {
		case strings.Contains(strings.ToLower(decoded.Error.Code), "content_filter"):
			return outbound.ErrAIContentFiltered
		case status == http.StatusTooManyRequests:
			return fmt.Errorf("%w: %s", outbound.ErrAIRateLimited, decoded.Error.Message)
		case status == http.StatusRequestTimeout:
			return fmt.Errorf("%w: %s", outbound.ErrAITimeout, decoded.Error.Message)
		case status >= 500:
			return fmt.Errorf("%w: %s", outbound.ErrAIUnavailable, decoded.Error.Message)
		default:
			return fmt.Errorf("%w: provider returned status %d: %s", outbound.ErrAIUnavailable, status, decoded.Error.Message)
		}
	}
	switch {
	case status == http.StatusTooManyRequests:
		return fmt.Errorf("%w: provider returned status %d", outbound.ErrAIRateLimited, status)
	case status == http.StatusRequestTimeout || status == http.StatusGatewayTimeout:
		return fmt.Errorf("%w: provider returned status %d", outbound.ErrAITimeout, status)
	default:
		return fmt.Errorf("%w: provider returned status %d", outbound.ErrAIUnavailable, status)
	}
}

func mapProviderCode(code, message string) error {
	if strings.Contains(strings.ToLower(code), "content_filter") {
		return outbound.ErrAIContentFiltered
	}
	return fmt.Errorf("%w: provider error %s: %s", outbound.ErrAIUnavailable, code, message)
}
