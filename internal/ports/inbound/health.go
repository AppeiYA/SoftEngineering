// Package inbound holds the interfaces that expose application operations.
// Inbound adapters (HTTP, gRPC, CLI) call these interfaces. They contain no
// implementation and no infrastructure types.
package inbound

import (
	"context"
	"time"
)

// HealthStatus is the state of the service.
type HealthStatus string

const (
	// HealthStatusUp means the service can serve requests.
	HealthStatusUp HealthStatus = "up"
	// HealthStatusDown means the service cannot serve requests.
	HealthStatusDown HealthStatus = "down"
)

// HealthReport is the result of one health check.
//
// Health checking is an operational concern, not a business entity, so this
// model lives with the port. It has no JSON or database tags: inbound
// adapters map it to their own response types.
type HealthReport struct {
	Status    HealthStatus
	Service   string
	Version   string
	StartedAt time.Time
	CheckedAt time.Time
}

// Uptime is the time between the start of the service and the check.
func (r HealthReport) Uptime() time.Duration {
	return r.CheckedAt.Sub(r.StartedAt)
}

// HealthCheck reports the health of the application.
type HealthCheck interface {
	Check(ctx context.Context) (HealthReport, error)
}
