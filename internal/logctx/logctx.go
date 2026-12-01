// Package logctx carries a *slog.Logger in a context.Context, so that the logger with its request-specific
// attributes (e.g. the file being imported) follows the context through all layers.
package logctx

import (
	"context"
	"log/slog"
)

type loggerKey struct{}

func With(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey{}, logger)
}

// From falls back to a logger that discards everything.
func From(ctx context.Context) *slog.Logger {
	if logger, ok := ctx.Value(loggerKey{}).(*slog.Logger); ok && logger != nil {
		return logger
	}

	return slog.New(slog.DiscardHandler)
}
