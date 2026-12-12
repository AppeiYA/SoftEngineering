// Package logging implements the outbound Logger port with the standard
// library log/slog package. It writes text or JSON records to stdout.
package logging

import (
	"context"
	"log/slog"
	"os"

	"github.com/seplatform/backend/internal/ports/outbound"
)

// Options configures the logger.
type Options struct {
	Level       slog.Level
	JSON        bool
	ServiceName string
	Version     string
}

// SlogLogger adapts log/slog to the outbound.Logger port.
type SlogLogger struct {
	logger *slog.Logger
}

var _ outbound.Logger = (*SlogLogger)(nil)

// New builds a logger.
func New(opts Options) *SlogLogger {
	handlerOpts := &slog.HandlerOptions{Level: opts.Level}

	var handler slog.Handler = slog.NewTextHandler(os.Stdout, handlerOpts)
	if opts.JSON {
		handler = slog.NewJSONHandler(os.Stdout, handlerOpts)
	}

	logger := slog.New(handler).With("service", opts.ServiceName, "version", opts.Version)
	return &SlogLogger{logger: logger}
}

// Debug writes a debug record.
func (l *SlogLogger) Debug(ctx context.Context, msg string, args ...any) {
	l.logger.DebugContext(ctx, msg, args...)
}

// Info writes an info record.
func (l *SlogLogger) Info(ctx context.Context, msg string, args ...any) {
	l.logger.InfoContext(ctx, msg, args...)
}

// Warn writes a warning record.
func (l *SlogLogger) Warn(ctx context.Context, msg string, args ...any) {
	l.logger.WarnContext(ctx, msg, args...)
}

// Error writes an error record.
func (l *SlogLogger) Error(ctx context.Context, msg string, args ...any) {
	l.logger.ErrorContext(ctx, msg, args...)
}
