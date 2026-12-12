package http

import (
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/shared/response"
)

// HealthHandler answers health requests. It only translates between HTTP and
// the use case. The JSON tags stay here, inside the adapter.
type HealthHandler struct {
	healthCheck inbound.HealthCheck
}

// NewHealthHandler builds the handler from its port.
func NewHealthHandler(healthCheck inbound.HealthCheck) *HealthHandler {
	return &HealthHandler{healthCheck: healthCheck}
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
		return err
	}

	status := fiber.StatusOK
	if report.Status == inbound.HealthStatusDown {
		status = fiber.StatusServiceUnavailable
	}

	return response.JSON(c, status, healthResponse{
		Status:        string(report.Status),
		Service:       report.Service,
		Version:       report.Version,
		StartedAt:     report.StartedAt.UTC(),
		CheckedAt:     report.CheckedAt.UTC(),
		UptimeSeconds: report.Uptime().Seconds(),
	})
}
