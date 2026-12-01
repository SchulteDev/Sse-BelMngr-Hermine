package cli

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/spf13/cobra"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/docintel"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/importer"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

// errImportFailures means the run completed, but documents failed to import.
var errImportFailures = errors.New("import incomplete")

// runImport carries on after a file fails and reports the failures only at the end; skipped files are no failures.
func runImport(ctx context.Context, cmd *cobra.Command, cfg Config) error {
	logger := newLogger(cmd.OutOrStdout(), cfg.LogLevel)
	ctx = logctx.With(ctx, logger)

	filesToImport, globErr := doublestar.FilepathGlob(cfg.FilesToImportGlob)
	if globErr != nil {
		return fmt.Errorf("failed to get files to import from glob pattern %q: %w", cfg.FilesToImportGlob, globErr)
	}
	logger.DebugContext(ctx, "Found files to import", slog.String("glob_pattern", cfg.FilesToImportGlob), slog.Int("count", len(filesToImport)))
	if len(filesToImport) == 0 {
		logger.InfoContext(ctx, "No files to import found")
		return nil
	}

	store, openErr := belegmanager.Open(ctx, cfg.BelegManagerDataDir)
	if openErr != nil {
		return openErr
	}
	defer func() {
		if closeErr := store.Close(); closeErr != nil {
			logger.WarnContext(ctx, "Failed to close BelegManager database", slog.Any("error", closeErr))
		}
	}()

	runAt := time.Now()
	backupPath, backupErr := store.Backup(ctx, runAt)
	if backupErr != nil {
		return backupErr
	}
	logger.InfoContext(ctx, "Backed up BelegManager database", slog.String("backup_file", backupPath))
	if pruneErr := store.PruneBackups(ctx, cfg.KeepBackups); pruneErr != nil {
		logger.WarnContext(ctx, "Failed to remove old BelegManager database backups", slog.Any("error", pruneErr))
	}

	analyzer := docintel.New(docintel.Config{Endpoint: cfg.DIEndpoint, Key: cfg.DIKey, Timeout: cfg.DITimeout})
	results := importer.New(analyzer, store, cfg.Concurrency).Run(ctx, filesToImport)

	logFilePath, logErr := importer.WriteLogFile(store.DataDir(), runAt, results)
	if logErr != nil {
		logger.WarnContext(ctx, "Failed to write CSV import log", slog.Any("error", logErr))
	} else {
		logger.InfoContext(ctx, "Wrote CSV import log", slog.String("csv_log_file", logFilePath))
	}

	if ctx.Err() != nil {
		return fmt.Errorf("import interrupted: %w", context.Cause(ctx))
	}

	return importFailuresErr(results)
}

func importFailuresErr(results []importer.Result) error {
	failed := 0
	for _, result := range results {
		if result.Err != nil {
			failed++
		}
	}
	if failed == 0 {
		return nil
	}

	return fmt.Errorf("%w: %d of %d documents failed, see the warnings above and the CSV import log",
		errImportFailures, failed, len(results))
}
