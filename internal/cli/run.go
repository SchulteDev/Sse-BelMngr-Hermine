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

// errImportFailures is returned by runImport when documents failed to import; the run itself completed.
var errImportFailures = errors.New("import incomplete")

// runImport backs up the BelegManager database, imports the files matching cfg.FilesToImportGlob and writes the
// CSV import log. Failures of single files are logged and do not stop the run, but make it return an error
// wrapping errImportFailures at the end. Files skipped as already imported are no failures.
func runImport(ctx context.Context, cmd *cobra.Command, cfg Config) error {
	logger := newLogger(cmd.OutOrStdout(), cfg.LogLevel)
	if cfg.ConfigFile != "" {
		logger.Info("Using config file", slog.String("config_file", cfg.ConfigFile))
	}
	ctx = logctx.With(ctx, logger)

	filesToImport, globErr := doublestar.FilepathGlob(cfg.FilesToImportGlob)
	if globErr != nil {
		return fmt.Errorf("failed to get files to import from glob pattern %q: %w", cfg.FilesToImportGlob, globErr)
	}
	logger.Debug("Found files to import", slog.String("glob_pattern", cfg.FilesToImportGlob), slog.Int("count", len(filesToImport)))
	if len(filesToImport) == 0 {
		logger.Info("No files to import found")
		return nil
	}

	store, openErr := belegmanager.Open(ctx, cfg.BelegManagerDataDir)
	if openErr != nil {
		return openErr
	}
	defer func() {
		if closeErr := store.Close(); closeErr != nil {
			logger.Warn("Failed to close BelegManager database", slog.Any("error", closeErr))
		}
	}()

	backupPath, backupErr := store.Backup(ctx)
	if backupErr != nil {
		return backupErr
	}
	logger.Info("Backed up BelegManager database", slog.String("backup_file", backupPath))
	if pruneErr := store.PruneBackups(ctx, cfg.KeepBackups); pruneErr != nil {
		logger.Warn("Failed to remove old BelegManager database backups", slog.Any("error", pruneErr))
	}

	analyzer := docintel.New(docintel.Config{Endpoint: cfg.DIEndpoint, Key: cfg.DIKey, Timeout: cfg.DITimeout})
	results := importer.New(analyzer, importer.BelegManagerStore{Store: store}, cfg.Concurrency).Run(ctx, filesToImport)

	logFilePath, logErr := importer.WriteLogFile(store.DataDir(), time.Now(), results)
	if logErr != nil {
		logger.Warn("Failed to write CSV import log", slog.Any("error", logErr))
	} else {
		logger.Info("Wrote CSV import log", slog.String("csv_log_file", logFilePath))
	}

	if ctx.Err() != nil {
		return fmt.Errorf("import interrupted: %w", context.Cause(ctx))
	}

	return importFailuresErr(results)
}

// importFailuresErr returns an error wrapping errImportFailures if any of results failed, else nil.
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
