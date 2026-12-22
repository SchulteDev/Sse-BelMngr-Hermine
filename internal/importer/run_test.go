package importer

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager/bmtest"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/docintel"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

const backupPrefix = "BelegManager-schultedevbackup-"

// runFilePaths returns the paths of the backup and the import log of a run starting now; it is exact only in a
// synctest bubble, whose clock stands still.
func runFilePaths(store *belegmanager.Store) (string, string) {
	timestamp := time.Now().Format(belegmanager.RunTimestampLayout)

	return filepath.Join(store.DataDir(), backupPrefix+timestamp+".db4"),
		filepath.Join(store.DataDir(), "_import-log-"+timestamp+".csv")
}

func contextWithLogs(t *testing.T, logs io.Writer) context.Context {
	t.Helper()

	return logctx.With(t.Context(), slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
}

func readFile(t *testing.T, path string) string {
	t.Helper()

	content, err := os.ReadFile(path)
	require.NoError(t, err)

	return string(content)
}

func TestImporter_Run_backsUpBeforeTheAnalysis(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := openBelegManagerStore(t)
		backupPath, logPath := runFilePaths(store)
		var logs bytes.Buffer
		analyzer := analyzerFunc(func(context.Context, string) (*docintel.AnalyzeResult, error) {
			assert.FileExists(t, backupPath)
			time.Sleep(time.Second) // the import log still gets the timestamp of the backup
			return invoiceResult(docintel.DocTypeInvoice), nil
		})

		err := New(analyzer, store, Options{}).Run(contextWithLogs(t, &logs), []string{writeInputFile(t, testFile, "invoice")})

		require.NoError(t, err)
		assert.Contains(t, readFile(t, logPath), ",imported,\n")
		assert.Equal(t, 1, countRows(t, openDatabase(t, store), "BmDoc_Beleg"))
		assert.Contains(t, logs.String(), `level=INFO msg="Backed up BelegManager database" backup_file=`)
		assert.Contains(t, logs.String(), `level=INFO msg="Wrote CSV import log" csv_log_file=`)
		assert.NotContains(t, logs.String(), "level=WARN")
	})
}

// TestImporter_Run_failedBackupAborts provokes the failure with an existing file of the backup's name.
func TestImporter_Run_failedBackupAborts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := openBelegManagerStore(t)
		db := openDatabase(t, store)
		backupPath, logPath := runFilePaths(store)
		bmtest.WriteFile(t, store.DataDir(), filepath.Base(backupPath), "existing backup")
		before, filesBefore := bmtest.DumpBmDocTables(t, db), bmtest.DataDirFiles(t, store.DataDir())
		var analyzeCalls atomic.Int32
		var logs bytes.Buffer
		analyzer := countingAnalyzer(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice)), &analyzeCalls)

		err := New(analyzer, store, Options{}).
			Run(contextWithLogs(t, &logs), []string{writeInputFile(t, testFile, "invoice")})

		require.ErrorContains(t, err, "failed to back up BelegManager database")
		require.NotErrorIs(t, err, ErrImportFailures)
		assert.Zero(t, analyzeCalls.Load())
		assert.Empty(t, logs.String(), "no file is processed")
		assert.Equal(t, before, bmtest.DumpBmDocTables(t, db))
		assert.NoFileExists(t, logPath)
		assert.Equal(t, filesBefore, bmtest.DataDirFiles(t, store.DataDir()))
		assert.Equal(t, "existing backup", readFile(t, backupPath))
	})
}

func TestImporter_Run_prunesBackups(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := openBelegManagerStore(t)
		backupPath, _ := runFilePaths(store)
		oldBackup := bmtest.WriteFile(t, store.DataDir(), backupPrefix+"19980101000000.db4", "x")

		require.NoError(t, New(staticAnalyzer(nil), store, Options{}).Run(t.Context(), nil))
		assert.FileExists(t, oldBackup, "all backups are kept by default")

		time.Sleep(time.Second)
		require.NoError(t, New(staticAnalyzer(nil), store, Options{KeepBackups: 2}).Run(t.Context(), nil))
		assert.NoFileExists(t, oldBackup)
		assert.FileExists(t, backupPath)
	})
}

// TestImporter_Run_failedPruningIsAWarning removes the second old backup as soon as the first one is pruned, so that
// pruning fails to remove it.
func TestImporter_Run_failedPruningIsAWarning(t *testing.T) {
	store := openBelegManagerStore(t)
	bmtest.WriteFile(t, store.DataDir(), backupPrefix+"19980101000000.db4", "x")
	secondBackup := bmtest.WriteFile(t, store.DataDir(), backupPrefix+"19990101000000.db4", "x")
	var logs bytes.Buffer
	logWriter := writerFunc(func(p []byte) (int, error) {
		if strings.Contains(string(p), "Removed old backup") {
			assert.NoError(t, os.Remove(secondBackup))
		}
		return logs.Write(p)
	})
	ctx := contextWithLogs(t, logWriter)

	err := New(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice)), store, Options{KeepBackups: 1}).
		Run(ctx, []string{writeInputFile(t, testFile, "invoice")})

	require.NoError(t, err)
	assert.Contains(t, logs.String(), `level=WARN msg="Failed to remove old BelegManager database backups" error="failed to remove old backup`)
	assert.Contains(t, logs.String(), `msg="Wrote CSV import log"`)
	assert.Equal(t, 1, countRows(t, openDatabase(t, store), "BmDoc_Beleg"))
}

// TestImporter_Run_failedImportLogIsAWarning provokes the failure with an existing file of the log's name.
func TestImporter_Run_failedImportLogIsAWarning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := openBelegManagerStore(t)
		_, logPath := runFilePaths(store)
		bmtest.WriteFile(t, store.DataDir(), filepath.Base(logPath), "existing log")
		var logs bytes.Buffer

		err := New(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice)), store, Options{}).
			Run(contextWithLogs(t, &logs), []string{writeInputFile(t, testFile, "invoice")})

		require.NoError(t, err)
		assert.Contains(t, logs.String(), `level=WARN msg="Failed to write CSV import log" error="failed to create CSV log file`)
		assert.NotContains(t, logs.String(), "Wrote CSV import log")
		assert.Equal(t, "existing log", readFile(t, logPath))
		assert.Equal(t, 1, countRows(t, openDatabase(t, store), "BmDoc_Beleg"))
	})
}

func TestImporter_Run_reportsFailedDocuments(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := openBelegManagerStore(t)
		_, logPath := runFilePaths(store)

		err := New(staticAnalyzer(invoiceResult("receipt", "receipt", docintel.DocTypeInvoice)), store, Options{}).
			Run(t.Context(), []string{writeInputFile(t, testFile, "invoice")})

		require.ErrorIs(t, err, ErrImportFailures)
		require.EqualError(t, err, "import incomplete: 2 of 3 documents failed, see the warnings above and the CSV import log")
		logContent := readFile(t, logPath)
		assert.Equal(t, 2, strings.Count(logContent, ",failed,"))
		assert.Equal(t, 1, strings.Count(logContent, ",imported,"))
	})
}

func TestImporter_Run_skippedFilesAreNoFailures(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := openBelegManagerStore(t)
		im := New(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice)), store, Options{})
		files := []string{writeInputFile(t, testFile, "invoice")}
		require.NoError(t, im.Run(t.Context(), files))
		time.Sleep(time.Second) // the runs need timestamps of their own
		_, logPath := runFilePaths(store)

		require.NoError(t, im.Run(t.Context(), files))

		assert.Contains(t, readFile(t, logPath), ",skipped,\n")
	})
}

func TestImporter_Run_interruptedWritesImportLog(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := openBelegManagerStore(t)
		_, logPath := runFilePaths(store)
		errStopped := errors.New("stopped")
		ctx, cancel := context.WithCancelCause(t.Context())
		analyzer := analyzerFunc(func(ctx context.Context, _ string) (*docintel.AnalyzeResult, error) {
			cancel(errStopped)
			return nil, ctx.Err()
		})

		err := New(analyzer, store, Options{}).Run(ctx, []string{writeInputFile(t, testFile, "invoice")})

		require.EqualError(t, err, "import interrupted: stopped")
		require.ErrorIs(t, err, errStopped)
		require.NotErrorIs(t, err, ErrImportFailures)
		assert.Contains(t, readFile(t, logPath), ",failed,context canceled\n")
	})
}
