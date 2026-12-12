// Package health holds the application operation that reports service health.
//
// Health is an operational concern. This package holds no domain entity. If
// the report must include dependency checks later, add an outbound port such
// as a Pinger and inject it here.
package health

import (
	"context"
	"strings"
	"time"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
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

// Check builds a health report.
func (s *ServiceHealth) Check(ctx context.Context) (inbound.HealthReport, error) {
	service := strings.TrimSpace(s.service)
	if service == "" {
		return inbound.HealthReport{}, customerrors.Internal("health_no_service_name", "service name is empty")
	}

	checkedAt := s.clock()
	if checkedAt.Before(s.startedAt) {
		return inbound.HealthReport{}, customerrors.Internal("health_invalid_time", "check time is before start time")
	}

	report := inbound.HealthReport{
		Status:    inbound.HealthStatusUp,
		Service:   service,
		Version:   s.version,
		StartedAt: s.startedAt,
		CheckedAt: checkedAt,
	}

	s.logger.Debug(ctx, "health checked",
		"status", string(report.Status),
		"uptime_ms", report.Uptime().Milliseconds(),
	)
	return report, nil
}
