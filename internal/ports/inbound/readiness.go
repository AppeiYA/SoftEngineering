package inbound

import "context"

// ReadinessChecker reports whether the application can serve requests.
//
// Readiness is an operational concern, not a business entity. A nil return
// means the service can serve traffic. An error means a required dependency
// is not available.
type ReadinessChecker interface {
	Check(ctx context.Context) error
}
