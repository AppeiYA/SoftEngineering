// Package customerrors holds reusable application errors. Use cases and
// adapters return these errors to say what went wrong in a transport-neutral
// way.
//
// The package must not import HTTP, database or any other infrastructure
// package. Inbound adapters translate the Kind into their own status codes.
package customerrors

import (
	"errors"
	"fmt"
)

// Kind is the class of an error.
type Kind string

const (
	// KindInvalid means the caller sent bad input.
	KindInvalid Kind = "invalid_argument"
	// KindUnauthorized means the caller is not authenticated.
	KindUnauthorized Kind = "unauthorized"
	// KindForbidden means the caller is authenticated but lacks the role or
	// right for this operation.
	KindForbidden Kind = "forbidden"
	// KindNotFound means the requested item does not exist.
	KindNotFound Kind = "not_found"
	// KindConflict means the request clashes with the current state.
	KindConflict Kind = "conflict"
	// KindUnavailable means a dependency is down. Retry may help.
	KindUnavailable Kind = "unavailable"
	// KindInternal means an unexpected failure. The cause stays private.
	KindInternal Kind = "internal"
)

// Error is an application error with a stable code and a safe message.
// Code is for clients and logs. Message is safe to show to clients.
type Error struct {
	Kind    Kind
	Code    string
	Message string
	Err     error
}

// New builds an application error without a cause.
func New(kind Kind, code, message string) *Error {
	return &Error{Kind: kind, Code: code, Message: message}
}

// Wrap adds context to an existing error.
func Wrap(err error, kind Kind, code, message string) *Error {
	return &Error{Kind: kind, Code: code, Message: message, Err: err}
}

// Invalid builds a KindInvalid error.
func Invalid(code, message string) *Error { return New(KindInvalid, code, message) }

// Unauthorized builds a KindUnauthorized error.
func Unauthorized(code, message string) *Error { return New(KindUnauthorized, code, message) }

// Forbidden builds a KindForbidden error.
func Forbidden(code, message string) *Error { return New(KindForbidden, code, message) }

// NotFound builds a KindNotFound error.
func NotFound(code, message string) *Error { return New(KindNotFound, code, message) }

// Conflict builds a KindConflict error.
func Conflict(code, message string) *Error { return New(KindConflict, code, message) }

// Unavailable builds a KindUnavailable error.
func Unavailable(code, message string) *Error { return New(KindUnavailable, code, message) }

// Internal builds a KindInternal error.
func Internal(code, message string) *Error { return New(KindInternal, code, message) }

// Error returns the message with the wrapped cause, if any.
func (e *Error) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Err)
	}
	return e.Message
}

// Unwrap returns the wrapped cause, if any.
func (e *Error) Unwrap() error { return e.Err }

// As returns the application error in the chain, if there is one.
func As(err error) (*Error, bool) {
	var appErr *Error
	if errors.As(err, &appErr) {
		return appErr, true
	}
	return nil, false
}

// KindOf returns the kind of the error in the chain. Errors that are not
// application errors count as KindInternal.
func KindOf(err error) Kind {
	if appErr, ok := As(err); ok {
		return appErr.Kind
	}
	return KindInternal
}

// CodeOf returns the code of the error in the chain, or an empty string.
func CodeOf(err error) string {
	if appErr, ok := As(err); ok {
		return appErr.Code
	}
	return ""
}

// PublicMessage returns a message that is safe to show to clients. The
// messages of KindInternal errors are hidden.
func PublicMessage(err error) string {
	if appErr, ok := As(err); ok && appErr.Kind != KindInternal && appErr.Message != "" {
		return appErr.Message
	}
	return "internal server error"
}

// IsInternal reports whether the error must be logged as a fault.
func IsInternal(err error) bool {
	return KindOf(err) == KindInternal
}
