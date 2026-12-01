package logctx

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFrom_withoutLoggerDiscards(t *testing.T) {
	logger := From(t.Context())

	assert.NotNil(t, logger)
	assert.False(t, logger.Enabled(t.Context(), slog.LevelError))
}

func TestWith_roundTrip(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	ctx := With(t.Context(), logger.With(slog.String("file", "a.pdf")))
	From(ctx).DebugContext(ctx, "Hello")

	assert.Contains(t, buf.String(), "msg=Hello")
	assert.Contains(t, buf.String(), "file=a.pdf")
}
