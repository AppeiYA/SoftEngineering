// Package health holds the application operations about service health.
package health

import (
	"context"
	"fmt"
	"time"

	domainhealth "github.com/seplatform/backend/internal/domain/health"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// ServiceHealth implements the inbound HealthCheck port.
type ServiceHealth struct {
	service   string
	version   string
	startedAt time.Time
	clock     func() time.Time
	logger    outbound.Logger
}

var _ inbound.HealthCheck = (*ServiceHealth)(nil)

// NewServiceHealth builds the use case. The clock is injected so tests can
// control time. The logger is an interface, not a concrete adapter.
func NewServiceHealth(
	service string,
	version string,
	startedAt time.Time,
	clock func() time.Time,
	logger outbound.Logger,
) *ServiceHealth {
	return &ServiceHealth{
		service:   service,
		version:   version,
		startedAt: startedAt,
		clock:     clock,
		logger:    logger,
	}
}

// Check builds a health report from the domain rules.
func (s *ServiceHealth) Check(ctx context.Context) (domainhealth.Report, error) {
	report, err := domainhealth.NewReport(s.service, s.version, s.startedAt, s.clock())
	if err != nil {
		return domainhealth.Report{}, fmt.Errorf("build health report: %w", err)
	}

	s.logger.Debug(ctx, "health checked", "status", string(report.Status), "uptime_ms", report.Uptime().Milliseconds())
	return report, nil
}
