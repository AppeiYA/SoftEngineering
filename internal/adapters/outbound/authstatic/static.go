// Package authstatic is a local identity verifier with a fixed set of static
// tokens. It exists so tests and local development do not need a hosted
// identity provider. A hosted provider becomes another adapter behind the
// same outbound.IdentityVerifier port.
package authstatic

import (
	"context"
	"fmt"
	"strings"

	"github.com/seplatform/backend/internal/ports/outbound"
)

// ProviderName is the provider value stored for users created by this
// verifier. It keeps static-token users apart from provider users when the
// project moves to a hosted identity provider.
const ProviderName = "static"

// StaticVerifier checks a credential against a fixed token map.
type StaticVerifier struct {
	tokens map[string]outbound.VerifiedIdentity
}

var _ outbound.IdentityVerifier = (*StaticVerifier)(nil)

// NewStaticVerifier parses the token list. Format: entries separated by ";",
// each entry "token:subject:email:displayName:roles". The roles field is a
// comma-separated list and may be empty; every new user still gets the
// student role. Token and subject are required.
//
// Example: "dev-alice:alice:alice@example.com:Alice:author;dev-bob:bob::Bob:"
func NewStaticVerifier(raw string) (*StaticVerifier, error) {
	tokens := make(map[string]outbound.VerifiedIdentity)
	for _, entry := range strings.Split(raw, ";") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.Split(entry, ":")
		if len(parts) != 5 {
			return nil, fmt.Errorf("authstatic: entry %q must have 5 fields token:subject:email:displayName:roles", maskEntry(parts))
		}
		token := strings.TrimSpace(parts[0])
		subject := strings.TrimSpace(parts[1])
		if token == "" || subject == "" {
			return nil, fmt.Errorf("authstatic: entry %q needs a token and a subject", maskEntry(parts))
		}
		if _, exists := tokens[token]; exists {
			return nil, fmt.Errorf("authstatic: token appears more than once")
		}

		var roles []string
		for _, role := range strings.Split(parts[4], ",") {
			role = strings.TrimSpace(role)
			if role != "" {
				roles = append(roles, role)
			}
		}

		tokens[token] = outbound.VerifiedIdentity{
			Provider:    ProviderName,
			Subject:     subject,
			Email:       strings.TrimSpace(parts[2]),
			DisplayName: strings.TrimSpace(parts[3]),
			Roles:       roles,
		}
	}
	if len(tokens) == 0 {
		return nil, fmt.Errorf("authstatic: at least one token entry is required")
	}
	return &StaticVerifier{tokens: tokens}, nil
}

// Verify returns the identity of a known token. An empty or unknown token
// returns outbound.ErrInvalidCredential.
func (v *StaticVerifier) Verify(_ context.Context, credential string) (outbound.VerifiedIdentity, error) {
	identity, ok := v.tokens[strings.TrimSpace(credential)]
	if !ok {
		return outbound.VerifiedIdentity{}, outbound.ErrInvalidCredential
	}
	roles := make([]string, len(identity.Roles))
	copy(roles, identity.Roles)
	identity.Roles = roles
	return identity, nil
}

// maskEntry hides the token value in parse errors.
func maskEntry(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	return "<redacted>:" + strings.Join(parts[1:], ":")
}
