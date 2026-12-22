package http

import (
	"github.com/gofiber/fiber/v3"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
	"github.com/seplatform/backend/internal/shared/response"
)

// ReadyHandler answers readiness requests. It calls the readiness use case
// and maps its result to HTTP. It never touches the database itself.
type ReadyHandler struct {
	checker inbound.ReadinessChecker
}

// NewReadyHandler builds the handler from its port.
func NewReadyHandler(checker inbound.ReadinessChecker) *ReadyHandler {
	return &ReadyHandler{checker: checker}
}

type readyResponse struct {
	Status string `json:"status"`
}

// Ready handles GET /ready. A failed check always returns an unavailable
// error, which the error handler turns into a 503 response with the standard
// error envelope. The use case keeps its own unavailable error; any other
// failure is wrapped here so readiness never becomes a 500.
func (h *ReadyHandler) Ready(c fiber.Ctx) error {
	if err := h.checker.Check(c.Context()); err != nil {
		if _, ok := customerrors.As(err); ok {
			return err
		}
		return customerrors.Wrap(err, customerrors.KindUnavailable, "not_ready", "service is not ready")
	}
	return response.OK(c, readyResponse{Status: "ready"})
}
