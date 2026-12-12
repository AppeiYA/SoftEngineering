// Package outbound holds the interfaces that use cases need from the outside
// world: logging, persistence, messaging and similar concerns. Use cases
// depend on these interfaces, and adapters implement them.
package outbound

import "context"

// Logger writes structured log records.
// The args are alternating keys and values, as in log/slog.
type Logger interface {
	Debug(ctx context.Context, msg string, args ...any)
	Info(ctx context.Context, msg string, args ...any)
	Warn(ctx context.Context, msg string, args ...any)
	Error(ctx context.Context, msg string, args ...any)
}
