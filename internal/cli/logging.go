package cli

import (
	"io"
	"log/slog"
	"time"
)

// newLogger returns a text logger writing to w that logs from level on, with the time of day only.
func newLogger(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if t, ok := a.Value.Any().(time.Time); ok && len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.String(slog.TimeKey, t.Format(time.TimeOnly))
			}
			return a
		},
	}))
}
