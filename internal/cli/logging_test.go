package cli

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

func Test_parseLogLevel(t *testing.T) {
	tests := map[string]slog.Level{
		"trace": logctx.LevelTrace,
		"debug": slog.LevelDebug,
		"info":  slog.LevelInfo,
		"":      slog.LevelInfo,
		"warn":  slog.LevelWarn,
		"error": slog.LevelError,
		"fatal": slog.LevelError,
		"panic": slog.LevelError,
		"DEBUG": slog.LevelDebug,
	}
	for input, expected := range tests {
		level, ok := parseLogLevel(input)
		assert.True(t, ok, input)
		assert.Equal(t, expected, level, input)
	}

	level, ok := parseLogLevel("verbose")
	assert.False(t, ok)
	assert.Equal(t, slog.LevelInfo, level)
}

func Test_newLogger(t *testing.T) {
	var buf bytes.Buffer
	logger := newLogger(&buf, "trace")
	logger.Log(t.Context(), logctx.LevelTrace, "very detailed", slog.String("file", "a.pdf"))

	assert.Contains(t, buf.String(), "level=TRACE")
	assert.Contains(t, buf.String(), `msg="very detailed" file=a.pdf`)

	buf.Reset()
	logger = newLogger(&buf, "verbose")
	logger.Debug("hidden")
	assert.Contains(t, buf.String(), "level=WARN")
	assert.NotContains(t, buf.String(), "hidden")
}
