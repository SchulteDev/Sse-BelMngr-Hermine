package cli

import (
	"bytes"
	"encoding/csv"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager"
)

func Test_runImport_noFilesToImport(t *testing.T) {
	var out bytes.Buffer
	cmd := NewRootCommand(BuildInfo{})
	cmd.SetOut(&out)
	cfg := Config{FilesToImportGlob: filepath.Join(t.TempDir(), "*.pdf"), LogLevel: "info"}

	require.NoError(t, runImport(t.Context(), cmd, cfg))
	assert.Contains(t, out.String(), `msg="No files to import found"`)
}

func Test_runImport_invalidDatabase(t *testing.T) {
	filesDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(filesDir, "invoice.pdf"), []byte("%PDF"), 0o600))
	cmd := NewRootCommand(BuildInfo{})
	cmd.SetOut(&bytes.Buffer{})
	cfg := Config{FilesToImportGlob: filepath.Join(filesDir, "*.pdf"), BelegManagerDataDir: t.TempDir()}

	err := runImport(t.Context(), cmd, cfg)

	require.ErrorIs(t, err, os.ErrNotExist)
}

func Test_runImport_documentFailureFailsRun(t *testing.T) {
	// given: Document Intelligence rejects the key (401 is not retried)
	diServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":{"code":"401","message":"Access denied"}}`, http.StatusUnauthorized)
	}))
	t.Cleanup(diServer.Close)
	dataDir := t.TempDir()
	dbFixture, readErr := os.ReadFile(filepath.Join("..", "belegmanager", "testdata", "BelegManager_empty.db4"))
	require.NoError(t, readErr)
	require.NoError(t, os.WriteFile(filepath.Join(dataDir, belegmanager.DatabaseFileName), dbFixture, 0o600))
	filesDir := t.TempDir()
	invoicePath := filepath.Join(filesDir, "invoice.pdf")
	require.NoError(t, os.WriteFile(invoicePath, []byte("%PDF"), 0o600))
	cmd := NewRootCommand(BuildInfo{})
	cmd.SetOut(&bytes.Buffer{})
	cfg := Config{
		FilesToImportGlob:   filepath.Join(filesDir, "*.pdf"),
		BelegManagerDataDir: dataDir,
		DIKey:               "test-key",
		DIEndpoint:          diServer.URL,
		Concurrency:         1,
		DITimeout:           time.Minute,
		LogLevel:            defaultLogLevel,
	}

	// when
	err := runImport(t.Context(), cmd, cfg)

	// then
	require.ErrorIs(t, err, errImportFailures)
	require.EqualError(t, err, "import incomplete: 1 of 1 documents failed, see the warnings above and the CSV import log")
	assert.Equal(t, 2, exitCode(err))
	logFiles, globErr := filepath.Glob(filepath.Join(dataDir, "_import-log-*.csv"))
	require.NoError(t, globErr)
	require.Len(t, logFiles, 1, "the CSV import log must be written despite the failure")
	logFile, openErr := os.Open(logFiles[0])
	require.NoError(t, openErr)
	t.Cleanup(func() { assert.NoError(t, logFile.Close()) })
	rows, csvErr := csv.NewReader(logFile).ReadAll()
	require.NoError(t, csvErr)
	require.Len(t, rows, 2)
	header, row := rows[0], rows[1]
	require.Len(t, row, len(header))
	assert.Equal(t, []string{"Status", "Error"}, header[len(header)-2:])
	assert.Equal(t, invoicePath, row[0])
	assert.Equal(t, "failed", row[len(row)-2])
	assert.Contains(t, row[len(row)-1], "HTTP status 401")
}

func Test_runImport_invalidGlob(t *testing.T) {
	cmd := NewRootCommand(BuildInfo{})
	cmd.SetOut(&bytes.Buffer{})
	cfg := Config{FilesToImportGlob: filepath.Join(t.TempDir(), "[invalid"), BelegManagerDataDir: t.TempDir()}

	err := runImport(t.Context(), cmd, cfg)

	require.ErrorContains(t, err, "failed to get files to import from glob pattern")
}
