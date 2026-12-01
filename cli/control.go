package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/hermine"
	"github.com/bmatcuk/doublestar/v4"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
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
		filepath.Join(belegManagerDirectoryCliArgument, hermine.BelMngrSqLiteDatabaseFileName)
	if _, err := os.Stat(absolutePathOfBelegManagerSqLiteDB); err != nil {
		return fmt.Errorf("BelegManager database file %q not accessible: %w", absolutePathOfBelegManagerSqLiteDB, err)
	}

	return nil
}

func run(cmd *cobra.Command, _ []string) error {
	initLogging(logLevelCliArgument)
	ctx := cmd.Context()

	filesToImport, globErr := doublestar.FilepathGlob(filesToImportGlobCliArgument)
	if globErr != nil {
		return fmt.Errorf("failed to get files to import from glob pattern %q: %w", filesToImportGlobCliArgument, globErr)
	}
	log.WithField("glob_pattern", filesToImportGlobCliArgument).
		Debugf("Found %d file(s) for glob pattern", len(filesToImport))
	if len(filesToImport) == 0 {
		log.Info("No files to import found")
		return nil
	}

	belegManagerDirectory, err := os.Open(belegManagerDirectoryCliArgument)
	if err != nil {
		return fmt.Errorf("failed to open BelegManager data directory: %w", err)
	}
	defer func() {
		if closeDirErr := belegManagerDirectory.Close(); closeDirErr != nil {
			log.WithError(closeDirErr).Debugf("Failed to close: %v", belegManagerDirectory)
		}
	}()

	sqLiteDB, openErr := hermine.OpenBelegManagerDB(ctx, absolutePathOfBelegManagerSqLiteDB)
	if openErr != nil {
		return openErr
	}
	defer hermine.CloseDB(sqLiteDB)

	backupPath, backupErr := hermine.BackupBelegManagerDB(ctx, sqLiteDB, absolutePathOfBelegManagerSqLiteDB)
	if backupErr != nil {
		return backupErr
	}
	log.WithField("backup_file", backupPath).Info("Backed up BelegManager database")
	if pruneErr := hermine.PruneBelegManagerBackups(absolutePathOfBelegManagerSqLiteDB, keepBackupsCliArgument); pruneErr != nil {
		log.WithError(pruneErr).Warn("Failed to remove old BelegManager database backups")
	}

	diConfig := hermine.DIConfig{Endpoint: diEndpointCliArgument, Key: diKeyCliArgument, Timeout: diTimeoutCliArgument}
	hermine.ProcessFiles(ctx, sqLiteDB, diConfig, concurrencyCliArgument, belegManagerDirectory, filesToImport)
	return nil
}
