// Package inbound holds the interfaces that expose application operations.
// Inbound adapters (HTTP, gRPC, CLI) call these interfaces. They contain no
// implementation and no infrastructure types.
package inbound

import (
	"context"

	"github.com/seplatform/backend/internal/domain/health"
)

// HealthCheck reports the health of the application.
type HealthCheck interface {
	Check(ctx context.Context) (health.Report, error)
}
