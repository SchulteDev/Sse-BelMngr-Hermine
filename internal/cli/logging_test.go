package cli

import (
	"bytes"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func Test_newLogger(t *testing.T) {
	var buf bytes.Buffer
	logger := newLogger(&buf, slog.LevelDebug)
	at := time.Date(2026, 12, 1, 9, 30, 15, 0, time.UTC)

	logger.Debug("Detailed", slog.String("file", "a.pdf"), slog.Time("due", at), slog.Group("g", slog.Time(slog.TimeKey, at)))

	assert.Regexp(t, `^time=\d\d:\d\d:\d\d level=DEBUG msg=Detailed file=a.pdf due=2026-12-01T09:30:15.000Z g.time=2026-12-01T09:30:15.000Z\n$`, buf.String(),
		"only the record's time is shortened to the time of day")

	buf.Reset()
	newLogger(&buf, slog.LevelInfo).Debug("Hidden")
	assert.Empty(t, buf.String())
}
