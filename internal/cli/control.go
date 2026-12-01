package cli

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/docintel"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/importer"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
	"github.com/bmatcuk/doublestar/v4"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	logLevelCliArgument                                            string
	absolutePathOfBelegManagerSqLiteDB                             string
	belegManagerDirectoryCliArgument, filesToImportGlobCliArgument string
	diEndpointCliArgument, diKeyCliArgument                        string
	diTimeoutCliArgument                                           time.Duration
	concurrencyCliArgument, keepBackupsCliArgument                 int
)

func validateCliArguments(_ *cobra.Command, _ []string) error {
	var errs []error
	if concurrencyCliArgument < 1 {
		errs = append(errs, fmt.Errorf("--concurrency must be at least 1, is %d", concurrencyCliArgument))
	}
	if diTimeoutCliArgument <= 0 {
		errs = append(errs, fmt.Errorf("--di-timeout must be positive, is %s", diTimeoutCliArgument))
	}
	if keepBackupsCliArgument < 0 {
		errs = append(errs, fmt.Errorf("--keep-backups must not be negative, is %d", keepBackupsCliArgument))
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}

	absolutePathOfBelegManagerSqLiteDB =
		filepath.Join(belegManagerDirectoryCliArgument, belegmanager.DatabaseFileName)
	if _, err := os.Stat(absolutePathOfBelegManagerSqLiteDB); err != nil {
		return fmt.Errorf("BelegManager database file %q not accessible: %w", absolutePathOfBelegManagerSqLiteDB, err)
	}

	return nil
}

func run(cmd *cobra.Command, _ []string) error {
	logger := newLogger(cmd.OutOrStdout(), logLevelCliArgument)
	if cfgFile := viper.ConfigFileUsed(); cfgFile != "" {
		logger.Info("Using config file", slog.String("config_file", cfgFile))
	}
	ctx := logctx.With(cmd.Context(), logger)

	filesToImport, globErr := doublestar.FilepathGlob(filesToImportGlobCliArgument)
	if globErr != nil {
		return fmt.Errorf("failed to get files to import from glob pattern %q: %w", filesToImportGlobCliArgument, globErr)
	}
	logger.Debug("Found files to import", slog.String("glob_pattern", filesToImportGlobCliArgument), slog.Int("count", len(filesToImport)))
	if len(filesToImport) == 0 {
		logger.Info("No files to import found")
		return nil
	}

	store, openErr := belegmanager.Open(ctx, belegManagerDirectoryCliArgument)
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
	if pruneErr := store.PruneBackups(ctx, keepBackupsCliArgument); pruneErr != nil {
		logger.Warn("Failed to remove old BelegManager database backups", slog.Any("error", pruneErr))
	}

	analyzer := docintel.New(docintel.Config{Endpoint: diEndpointCliArgument, Key: diKeyCliArgument, Timeout: diTimeoutCliArgument})
	results := importer.New(analyzer, importer.BelegManagerStore{Store: store}, concurrencyCliArgument).Run(ctx, filesToImport)
	logFilePath, logErr := importer.WriteLogFile(store.DataDir(), time.Now(), results)
	if logErr != nil {
		logger.Warn("Failed to write CSV import log", slog.Any("error", logErr))
	} else {
		logger.Info("Wrote CSV import log", slog.String("csv_log_file", logFilePath))
	}

	return nil
}
