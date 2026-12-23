// Package response holds the standard HTTP response format.
//
// This package is a transport concern. Only inbound HTTP adapters import it.
// Domain and use-case code must not depend on it, and its types carry no
// business rules.
package response

import (
	"errors"

	"github.com/gofiber/fiber/v3"

	"github.com/seplatform/backend/internal/shared/customerrors"
)

// Envelope is the body of every success response.
type Envelope struct {
	Data any `json:"data"`
}

// ErrorBody describes one error for clients.
type ErrorBody struct {
	Code    string `json:"code,omitempty"`
	Message string `json:"message"`
}

// ErrorEnvelope is the body of every error response.
type ErrorEnvelope struct {
	Error ErrorBody `json:"error"`
}

// JSON writes a JSON body with the given status code.
func JSON(c fiber.Ctx, status int, data any) error {
	return c.Status(status).JSON(Envelope{Data: data})
}

// OK writes a 200 response.
func OK(c fiber.Ctx, data any) error {
	return JSON(c, fiber.StatusOK, data)
}

// Created writes a 201 response.
func Created(c fiber.Ctx, data any) error {
	return JSON(c, fiber.StatusCreated, data)
}

// Error writes the standard error body for err. The status code comes from
// the error kind. Unknown errors become a 500 with a hidden message.
func Error(c fiber.Ctx, err error) error {
	status, body := FromError(err)
	return c.Status(status).JSON(ErrorEnvelope{Error: body})
}

// FromError maps an error to a status code and a client-safe body.
func FromError(err error) (int, ErrorBody) {
	var fiberErr *fiber.Error
	if errors.As(err, &fiberErr) {
		return fiberErr.Code, ErrorBody{Code: codeForStatus(fiberErr.Code), Message: fiberErr.Message}
	}

	return statusForKind(customerrors.KindOf(err)), ErrorBody{
		Code:    customerrors.CodeOf(err),
		Message: customerrors.PublicMessage(err),
	}
}

func statusForKind(kind customerrors.Kind) int {
	switch kind {
	case customerrors.KindInvalid:
		return fiber.StatusBadRequest
	case customerrors.KindUnauthorized:
		return fiber.StatusUnauthorized
	case customerrors.KindForbidden:
		return fiber.StatusForbidden
	case customerrors.KindNotFound:
		return fiber.StatusNotFound
	case customerrors.KindConflict:
		return fiber.StatusConflict
	case customerrors.KindUnavailable:
		return fiber.StatusServiceUnavailable
	default:
		return fiber.StatusInternalServerError
	}
}

func codeForStatus(status int) string {
	switch status {
	case fiber.StatusBadRequest:
		return string(customerrors.KindInvalid)
	case fiber.StatusUnauthorized:
		return string(customerrors.KindUnauthorized)
	case fiber.StatusForbidden:
		return string(customerrors.KindForbidden)
	case fiber.StatusNotFound:
		return string(customerrors.KindNotFound)
	case fiber.StatusConflict:
		return string(customerrors.KindConflict)
	case fiber.StatusServiceUnavailable:
		return string(customerrors.KindUnavailable)
	default:
		return ""
	}
}
