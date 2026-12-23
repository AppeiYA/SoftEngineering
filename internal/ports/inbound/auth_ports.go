package inbound

import "context"

// Authenticator turns a credential from an HTTP request into the verified
// identity of the caller. The HTTP middleware depends on this port. The
// credential format belongs to the adapter; use cases never see it.
//
// The implementation verifies the credential through the configured identity
// verifier, maps the provider subject to an internal user, and loads the
// roles stored for that user. A missing or invalid credential returns an
// application error of kind unauthorized.
type Authenticator interface {
	Authenticate(ctx context.Context, credential string) (Identity, error)
}
