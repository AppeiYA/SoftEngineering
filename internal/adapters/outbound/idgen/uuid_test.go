package idgen_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/seplatform/backend/internal/adapters/outbound/idgen"
)

func TestUUIDGeneratorReturnsUniqueVersion4IDs(t *testing.T) {
	gen := idgen.NewUUIDGenerator()

	seen := make(map[string]struct{}, 100)
	for i := 0; i < 100; i++ {
		raw, err := gen.NewID(context.Background())
		if err != nil {
			t.Fatalf("new id: %v", err)
		}
		if len(raw) != 36 {
			t.Fatalf("id %q has length %d, want 36", raw, len(raw))
		}
		parsed, err := uuid.Parse(raw)
		if err != nil {
			t.Fatalf("id %q is not a uuid: %v", raw, err)
		}
		if parsed.Version() != 4 {
			t.Fatalf("id %q has version %d, want 4", raw, parsed.Version())
		}
		if _, exists := seen[raw]; exists {
			t.Fatalf("id %q was returned twice", raw)
		}
		seen[raw] = struct{}{}
	}
}

func TestUUIDGeneratorStopsOnCancelledContext(t *testing.T) {
	gen := idgen.NewUUIDGenerator()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := gen.NewID(ctx); err == nil {
		t.Fatal("expected an error for a cancelled context, got nil")
	}
}
