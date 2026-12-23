package prompts_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/seplatform/backend/internal/ai/prompts"
)

func TestGetAndLatest(t *testing.T) {
	p, err := prompts.Get("lesson_tutor_explain", 1)
	if err != nil {
		t.Fatalf("get prompt: %v", err)
	}
	if p.ID != "lesson_tutor_explain" || p.Version != 1 || p.Purpose == "" {
		t.Fatalf("prompt = %+v, want version 1 with a purpose", p)
	}

	latest, err := prompts.Latest("lesson_tutor_explain")
	if err != nil {
		t.Fatalf("latest prompt: %v", err)
	}
	if latest.Version != 1 {
		t.Fatalf("latest version = %d, want 1", latest.Version)
	}
}

func TestGetMissingPrompt(t *testing.T) {
	if _, err := prompts.Get("missing", 1); !errors.As(err, new(prompts.ErrNotFound)) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
	if _, err := prompts.Get("lesson_tutor_explain", 99); !errors.As(err, new(prompts.ErrNotFound)) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
	if _, err := prompts.Latest("missing"); !errors.As(err, new(prompts.ErrNotFound)) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestRenderFillsVariables(t *testing.T) {
	p, err := prompts.Get("lesson_tutor_explain", 1)
	if err != nil {
		t.Fatalf("get prompt: %v", err)
	}
	system, user, err := prompts.Render(p, map[string]string{
		"lesson_title":     "Interfaces in Go",
		"lesson_content":   "An interface is a set of method signatures.",
		"student_question": "Why use a small interface?",
	})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if system != p.System {
		t.Fatal("system message must stay as registered")
	}
	if !strings.Contains(user, "Interfaces in Go") || !strings.Contains(user, "Why use a small interface?") {
		t.Fatalf("user prompt = %q, want the filled values", user)
	}
	if strings.Contains(user, "{{") {
		t.Fatalf("user prompt still has a placeholder: %q", user)
	}
}

func TestRenderRejectsMissingVariable(t *testing.T) {
	p, err := prompts.Get("lesson_tutor_explain", 1)
	if err != nil {
		t.Fatalf("get prompt: %v", err)
	}
	if _, _, err := prompts.Render(p, map[string]string{"lesson_title": "Go"}); err == nil {
		t.Fatal("render must fail when a variable is missing")
	}
}
