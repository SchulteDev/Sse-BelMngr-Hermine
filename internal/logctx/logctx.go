// Package logctx carries a *slog.Logger in a context.Context, so that the logger with its request-specific
// attributes (e.g. the file being imported) follows the context through all layers.
package logctx

import (
	"context"
	"log/slog"
)

// LevelTrace is the level for very detailed logs, below slog.LevelDebug.
const LevelTrace = slog.LevelDebug - 4

type loggerKey struct{}

// With returns a copy of ctx that carries logger.
func With(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey{}, logger)
}

// From returns the logger carried by ctx, or a logger discarding all records if there is none.
func From(ctx context.Context) *slog.Logger {
	if logger, ok := ctx.Value(loggerKey{}).(*slog.Logger); ok && logger != nil {
		return logger
	}

	return slog.New(slog.DiscardHandler)
}
