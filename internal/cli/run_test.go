package cli

import (
	"bytes"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_runImport_noFilesToImport(t *testing.T) {
	var out bytes.Buffer
	cfg := Config{FilesToImportGlob: filepath.Join(t.TempDir(), "*.pdf"), LogLevel: slog.LevelInfo}

	require.NoError(t, runImport(t.Context(), &out, cfg))
	assert.Contains(t, out.String(), `msg="No files to import found"`)
}

func Test_runImport_ignoresDirectories(t *testing.T) {
	filesDir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(filesDir, "folder.pdf"), 0o700))
	var out bytes.Buffer
	cfg := Config{FilesToImportGlob: filepath.Join(filesDir, "*.pdf"), LogLevel: slog.LevelInfo, BelegManagerDataDir: t.TempDir()}

	require.NoError(t, runImport(t.Context(), &out, cfg))
	assert.Contains(t, out.String(), `msg="No files to import found"`)
}

func Test_runImport_invalidDatabase(t *testing.T) {
	filesDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(filesDir, "invoice.pdf"), []byte("%PDF"), 0o600))
	cfg := Config{FilesToImportGlob: filepath.Join(filesDir, "*.pdf"), BelegManagerDataDir: t.TempDir()}

	err := runImport(t.Context(), io.Discard, cfg)

	require.ErrorIs(t, err, os.ErrNotExist)
}

func Test_runImport_invalidGlob(t *testing.T) {
	cfg := Config{FilesToImportGlob: filepath.Join(t.TempDir(), "[invalid"), BelegManagerDataDir: t.TempDir()}

	err := runImport(t.Context(), io.Discard, cfg)

	require.ErrorContains(t, err, "failed to get files to import from glob pattern")
}
