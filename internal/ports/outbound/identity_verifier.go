package outbound

import (
	"context"
	"errors"
)

// ErrInvalidCredential says that a credential is missing, malformed, expired
// or unknown. Verifier adapters return it; the authentication use case turns
// it into a public unauthorized error.
var ErrInvalidCredential = errors.New("credential is not valid")

// VerifiedIdentity is the result of a successful credential check. It holds
// only plain values from the provider. Roles are optional claims that are
// used only when a new user is created; stored roles are read from the
// database on every later request.
type VerifiedIdentity struct {
	Provider    string
	Subject     string
	Email       string
	DisplayName string
	Roles       []string
}

// IdentityVerifier checks a credential against an authentication provider.
// The provider-specific logic stays behind this port: token validation, JWKS
// or introspection for a hosted OIDC provider, a static map for local
// development.
type IdentityVerifier interface {
	Verify(ctx context.Context, credential string) (VerifiedIdentity, error)
}
