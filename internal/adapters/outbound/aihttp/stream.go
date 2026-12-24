package aihttp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/seplatform/backend/internal/ports/outbound"
)

type streamChunk struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Delta        struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// stream is the outbound.LanguageModelStream of one streaming request.
type stream struct {
	body    io.ReadCloser
	scanner *bufio.Scanner
	done    bool
}

var _ outbound.LanguageModelStream = (*stream)(nil)

// Stream opens a streaming chat completion and returns a reader of chunks.
func (c *Client) Stream(ctx context.Context, req outbound.LanguageModelRequest) (outbound.LanguageModelStream, error) {
	payload, err := buildRequest(req, true)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, outbound.ErrAIInvalidOutput
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, outbound.ErrAIUnavailable
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	if c.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, mapTransportError(err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		return nil, mapStatusError(resp.StatusCode, raw)
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	return &stream{body: resp.Body, scanner: scanner}, nil
}

// Recv returns the next chunk, or io.EOF after the provider sends [DONE] or
// closes the stream.
func (s *stream) Recv(_ context.Context) (outbound.StreamChunk, error) {
	if s.done {
		return outbound.StreamChunk{}, io.EOF
	}
	for s.scanner.Scan() {
		line := strings.TrimSpace(s.scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			s.done = true
			return outbound.StreamChunk{}, io.EOF
		}

		var decoded streamChunk
		if err := json.Unmarshal([]byte(data), &decoded); err != nil {
			return outbound.StreamChunk{}, outbound.ErrAIInvalidOutput
		}
		if decoded.Error != nil {
			return outbound.StreamChunk{}, mapProviderCode(decoded.Error.Code, decoded.Error.Message)
		}
		if len(decoded.Choices) == 0 {
			continue
		}

		choice := decoded.Choices[0]
		chunk := outbound.StreamChunk{
			Delta:        choice.Delta.Content,
			FinishReason: choice.FinishReason,
		}
		if len(choice.Delta.ToolCalls) > 0 {
			call := choice.Delta.ToolCalls[0]
			chunk.ToolCall = &outbound.ToolCall{
				ID:        call.ID,
				Name:      call.Function.Name,
				Arguments: []byte(call.Function.Arguments),
			}
		}
		if decoded.Usage != nil {
			chunk.Usage = &outbound.TokenUsage{
				InputTokens:  decoded.Usage.PromptTokens,
				OutputTokens: decoded.Usage.CompletionTokens,
				TotalTokens:  decoded.Usage.TotalTokens,
			}
			if chunk.Usage.TotalTokens == 0 {
				chunk.Usage.TotalTokens = chunk.Usage.InputTokens + chunk.Usage.OutputTokens
			}
		}
		return chunk, nil
	}
	if err := s.scanner.Err(); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return outbound.StreamChunk{}, outbound.ErrAITimeout
		}
		return outbound.StreamChunk{}, outbound.ErrAIUnavailable
	}
	s.done = true
	return outbound.StreamChunk{}, io.EOF
}

// Close closes the response body.
func (s *stream) Close() error {
	if s.body == nil {
		return nil
	}
	return s.body.Close()
}
