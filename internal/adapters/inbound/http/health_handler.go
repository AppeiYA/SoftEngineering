package http

import (
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"

	domainhealth "github.com/seplatform/backend/internal/domain/health"
	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
)

// HealthHandler answers health requests. It only translates between HTTP and
// the use case.
type HealthHandler struct {
	healthCheck inbound.HealthCheck
	logger      outbound.Logger
}

// NewHealthHandler builds the handler from its port.
func NewHealthHandler(healthCheck inbound.HealthCheck, logger outbound.Logger) *HealthHandler {
	return &HealthHandler{healthCheck: healthCheck, logger: logger}
}

type healthResponse struct {
	Status        string    `json:"status"`
	Service       string    `json:"service"`
	Version       string    `json:"version"`
	StartedAt     time.Time `json:"started_at"`
	CheckedAt     time.Time `json:"checked_at"`
	UptimeSeconds float64   `json:"uptime_seconds"`
}

// Check handles GET /health.
func (h *HealthHandler) Check(c fiber.Ctx) error {
	report, err := h.healthCheck.Check(c.Context())
	if err != nil {
		return fmt.Errorf("check health: %w", err)
	}

	status := fiber.StatusOK
	if report.Status == domainhealth.StatusDown {
		status = fiber.StatusServiceUnavailable
	}

	return c.Status(status).JSON(healthResponse{
		Status:        string(report.Status),
		Service:       report.Service,
		Version:       report.Version,
		StartedAt:     report.StartedAt.UTC(),
		CheckedAt:     report.CheckedAt.UTC(),
		UptimeSeconds: report.Uptime().Seconds(),
	})
}
