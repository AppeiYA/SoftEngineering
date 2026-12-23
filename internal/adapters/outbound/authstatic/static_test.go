package authstatic_test

import (
	"context"
	"errors"
	"testing"

	"github.com/seplatform/backend/internal/adapters/outbound/authstatic"
	"github.com/seplatform/backend/internal/ports/outbound"
)

func TestStaticVerifierReturnsKnownToken(t *testing.T) {
	verifier, err := authstatic.NewStaticVerifier("dev-alice:alice:alice@example.com:Alice:author,student;dev-bob:bob::Bob:")
	if err != nil {
		t.Fatalf("build verifier: %v", err)
	}

	got, err := verifier.Verify(context.Background(), "dev-alice")
	if err != nil {
		t.Fatalf("verify known token: %v", err)
	}
	if got.Provider != "static" || got.Subject != "alice" || got.Email != "alice@example.com" || got.DisplayName != "Alice" {
		t.Fatalf("identity = %+v, want alice fields", got)
	}
	if len(got.Roles) != 2 || got.Roles[0] != "author" || got.Roles[1] != "student" {
		t.Fatalf("roles = %v, want author and student", got.Roles)
	}

	// A copy of the roles must be returned, so a caller cannot change the map.
	got.Roles[0] = "mutated"
	again, err := verifier.Verify(context.Background(), "dev-alice")
	if err != nil {
		t.Fatalf("verify again: %v", err)
	}
	if again.Roles[0] != "author" {
		t.Fatalf("stored roles changed to %v", again.Roles)
	}
}

func TestStaticVerifierRejectsUnknownToken(t *testing.T) {
	verifier, err := authstatic.NewStaticVerifier("dev-alice:alice::Alice:")
	if err != nil {
		t.Fatalf("build verifier: %v", err)
	}

	for _, token := range []string{"", "wrong", "dev-alice "} {
		_, err := verifier.Verify(context.Background(), token)
		if token == "dev-alice " {
			// The verifier trims the credential, so the padded token is valid.
			if err != nil {
				t.Fatalf("verify padded token: %v", err)
			}
			continue
		}
		if !errors.Is(err, outbound.ErrInvalidCredential) {
			t.Fatalf("verify %q error = %v, want ErrInvalidCredential", token, err)
		}
	}
}

func TestStaticVerifierRejectsBadConfig(t *testing.T) {
	cases := []string{
		"",
		"   ",
		"dev-alice:alice",
		":alice::Alice:",
		"dev-alice::alice::Alice:",
		"dev-alice:alice::Alice:;dev-alice:bob::Bob:",
	}
	for _, raw := range cases {
		if _, err := authstatic.NewStaticVerifier(raw); err == nil {
			t.Fatalf("config %q must be rejected", raw)
		}
	}
}
