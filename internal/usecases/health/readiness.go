package health

import (
	"context"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

// ServiceReadiness implements the inbound ReadinessChecker port. It pings the
// database on every call and reports a public unavailable error when the ping
// fails. The cause is kept for the log.
type ServiceReadiness struct {
	pinger outbound.Pinger
}

var _ inbound.ReadinessChecker = (*ServiceReadiness)(nil)

// NewServiceReadiness builds the readiness use case around a pinger.
func NewServiceReadiness(pinger outbound.Pinger) *ServiceReadiness {
	return &ServiceReadiness{pinger: pinger}
}

// Check pings the dependency. A failed ping means the service is not ready.
func (s *ServiceReadiness) Check(ctx context.Context) error {
	if s.pinger == nil {
		return customerrors.Unavailable("not_ready", "service is not ready")
	}
	if err := s.pinger.Ping(ctx); err != nil {
		return customerrors.Wrap(err, customerrors.KindUnavailable, "not_ready", "service is not ready")
	}
	return nil
}
