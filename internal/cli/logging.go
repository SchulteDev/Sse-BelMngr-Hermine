package cli

import (
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

// parseLogLevel maps the log levels known from earlier versions (trace … panic) to slog levels.
func parseLogLevel(logLevel string) (slog.Level, bool) {
	switch strings.ToLower(strings.TrimSpace(logLevel)) {
	case "trace":
		return logctx.LevelTrace, true
	case "debug":
		return slog.LevelDebug, true
	case "info", "":
		return slog.LevelInfo, true
	case "warn", "warning":
		return slog.LevelWarn, true
	case "error", "fatal", "panic":
		return slog.LevelError, true
	default:
		return slog.LevelInfo, false
	}
}

// newLogger returns a text logger writing to w. An invalid logLevel falls back to info and is reported with a warning.
func newLogger(w io.Writer, logLevel string) *slog.Logger {
	level, valid := parseLogLevel(logLevel)
	logger := slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) > 0 {
				return a
			}
			switch a.Key {
			case slog.TimeKey:
				if t, ok := a.Value.Any().(time.Time); ok {
					return slog.String(slog.TimeKey, t.Format(time.TimeOnly))
				}
			case slog.LevelKey:
				if l, ok := a.Value.Any().(slog.Level); ok && l <= logctx.LevelTrace {
					return slog.String(slog.LevelKey, "TRACE")
				}
			}
			return a
		},
	}))
	if !valid {
		logger.Warn("Invalid log level configured, using info", slog.String("log_level", logLevel))
	}

	return logger
}
