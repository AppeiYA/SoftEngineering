package aihttp_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/seplatform/backend/internal/adapters/outbound/aihttp"
	"github.com/seplatform/backend/internal/ports/outbound"
)

func newClient(t *testing.T, handler http.HandlerFunc, timeout time.Duration) *aihttp.Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client, err := aihttp.NewClient(aihttp.Options{BaseURL: server.URL, APIKey: "test-key", Timeout: timeout})
	if err != nil {
		t.Fatalf("build client: %v", err)
	}
	return client
}

func TestClientCompleteWithRecordedResponse(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody map[string]any
	client := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		_ = decodeJSON(r.Body, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"choices":[{"finish_reason":"stop","message":{"content":"An interface names behaviour.","tool_calls":[{"id":"call-1","function":{"name":"lookup","arguments":"{\"topic\":\"go\"}"}}]}}],
			"usage":{"prompt_tokens":12,"completion_tokens":5,"total_tokens":17}
		}`)
	}, 5*time.Second)

	resp, err := client.Complete(context.Background(), outbound.LanguageModelRequest{
		Provider: "openai-compatible",
		Model:    "test-model",
		Messages: []outbound.ChatMessage{
			{Role: outbound.ChatRoleSystem, Content: "You are a tutor."},
			{Role: outbound.ChatRoleUser, Content: "What is an interface?"},
		},
		JSONSchema: &outbound.JSONSchema{Name: "answer", Schema: []byte(`{"type":"object"}`), Strict: true},
		Tools:      []outbound.ToolDefinition{{Name: "lookup", Description: "find", Parameters: []byte(`{"type":"object"}`)}},
	})
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if gotPath != "/chat/completions" || gotAuth != "Bearer test-key" {
		t.Fatalf("request path/auth = %q/%q, want /chat/completions and Bearer test-key", gotPath, gotAuth)
	}
	if gotBody["model"] != "test-model" {
		t.Fatalf("model = %v, want test-model", gotBody["model"])
	}
	if _, ok := gotBody["response_format"]; !ok {
		t.Fatal("response_format is missing for a schema request")
	}
	if tools, ok := gotBody["tools"].([]any); !ok || len(tools) != 1 {
		t.Fatalf("tools = %v, want one tool", gotBody["tools"])
	}
	if resp.Content != "An interface names behaviour." {
		t.Fatalf("content = %q", resp.Content)
	}
	if resp.Usage.InputTokens != 12 || resp.Usage.OutputTokens != 5 || resp.Usage.TotalTokens != 17 {
		t.Fatalf("usage = %+v, want 12/5/17", resp.Usage)
	}
	if len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "lookup" || string(resp.ToolCalls[0].Arguments) != `{"topic":"go"}` {
		t.Fatalf("tool calls = %+v, want one lookup call", resp.ToolCalls)
	}
}

func TestClientCompleteMapsProviderErrors(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		body    string
		wantErr error
	}{
		{name: "rate limited", status: http.StatusTooManyRequests, body: `{"error":{"code":"rate_limit","message":"slow down"}}`, wantErr: outbound.ErrAIRateLimited},
		{name: "provider outage", status: http.StatusBadGateway, body: `{"error":{"code":"server_error","message":"down"}}`, wantErr: outbound.ErrAIUnavailable},
		{name: "content filter status", status: http.StatusBadRequest, body: `{"error":{"code":"content_filter","message":"blocked"}}`, wantErr: outbound.ErrAIContentFiltered},
		{name: "content filter finish reason", status: http.StatusOK, body: `{"choices":[{"finish_reason":"content_filter","message":{"content":""}}]}`, wantErr: outbound.ErrAIContentFiltered},
		{name: "invalid json", status: http.StatusOK, body: `not json`, wantErr: outbound.ErrAIInvalidOutput},
		{name: "no choices", status: http.StatusOK, body: `{"choices":[]}`, wantErr: outbound.ErrAIInvalidOutput},
		{name: "request timeout status", status: http.StatusRequestTimeout, body: ``, wantErr: outbound.ErrAITimeout},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := newClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}, 5*time.Second)

			_, err := client.Complete(context.Background(), outbound.LanguageModelRequest{
				Model:    "test-model",
				Messages: []outbound.ChatMessage{{Role: outbound.ChatRoleUser, Content: "hi"}},
			})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestClientCompleteMapsTimeout(t *testing.T) {
	client := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"late"}}]}`)
	}, 30*time.Millisecond)

	_, err := client.Complete(context.Background(), outbound.LanguageModelRequest{
		Model:    "test-model",
		Messages: []outbound.ChatMessage{{Role: outbound.ChatRoleUser, Content: "hi"}},
	})
	if !errors.Is(err, outbound.ErrAITimeout) {
		t.Fatalf("error = %v, want ErrAITimeout", err)
	}
}

// TestClientCompleteWithFakeProviderThroughUsecase proves the adapter works
// with a fake provider: the fake answers through the same port contract.
func TestClientRejectsBadRequestShape(t *testing.T) {
	client := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("server must not be called for a request without a model")
	}, time.Second)

	if _, err := client.Complete(context.Background(), outbound.LanguageModelRequest{}); !errors.Is(err, outbound.ErrAIInvalidOutput) {
		t.Fatalf("error = %v, want ErrAIInvalidOutput", err)
	}
}

func TestClientStreamReadsChunks(t *testing.T) {
	client := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Hel\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"lo\"},\"finish_reason\":\"stop\"}]}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}, 5*time.Second)

	stream, err := client.Stream(context.Background(), outbound.LanguageModelRequest{
		Model:    "test-model",
		Messages: []outbound.ChatMessage{{Role: outbound.ChatRoleUser, Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	defer stream.Close()

	var out strings.Builder
	for {
		chunk, err := stream.Recv(context.Background())
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("recv: %v", err)
		}
		out.WriteString(chunk.Delta)
		if chunk.FinishReason == "stop" {
			break
		}
	}
	if out.String() != "Hello" {
		t.Fatalf("streamed content = %q, want Hello", out.String())
	}
}

func decodeJSON(r io.Reader, dst *map[string]any) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}
