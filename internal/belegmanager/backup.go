package belegmanager

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

const backupInfix = "-schultedevbackup-"

// Backup relies on `VACUUM INTO` refusing to overwrite an existing backup.
func (s *Store) Backup(ctx context.Context, at time.Time) (string, error) {
	if err := s.lockDB(ctx); err != nil {
		return "", err
	}
	defer s.unlockDB()

	fpWithoutFileEnding := strings.TrimSuffix(s.dbPath, DatabaseFileExtension)
	backupPath := fpWithoutFileEnding + backupInfix + at.Format(RunTimestampLayout) + DatabaseFileExtension

	vacuumIntoQuery := "VACUUM INTO " + quoteSQLiteStringLiteral(backupPath)
	if _, vacuumErr := s.db.ExecContext(ctx, vacuumIntoQuery); vacuumErr != nil {
		return "", fmt.Errorf("failed to back up BelegManager database to %q: %w", backupPath, vacuumErr)
	}

	return backupPath, nil
}

func quoteSQLiteStringLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// PruneBackups also removes backups named by older versions, whose timestamps lack milliseconds.
func (s *Store) PruneBackups(ctx context.Context, keep int) error {
	if keep <= 0 {
		return nil
	}
	if err := s.lockDB(ctx); err != nil {
		return err
	}
	defer s.unlockDB()

	backups, listErr := listBackups(s.dbPath)
	if listErr != nil {
		return listErr
	}

	var removeErrs []error
	for _, backup := range backups[:max(len(backups)-keep, 0)] {
		if removeErr := s.root.Remove(backup.name); removeErr != nil {
			removeErrs = append(removeErrs, fmt.Errorf("failed to remove old backup: %w", removeErr))
			continue
		}
		logctx.From(ctx).DebugContext(ctx, "Removed old backup", slog.String("backup_file", filepath.Join(s.dataDir, backup.name)))
	}

	return errors.Join(removeErrs...)
}

type backupFile struct {
	name      string
	timestamp time.Time
}

func listBackups(dbFilePath string) ([]backupFile, error) {
	backupDir := filepath.Dir(dbFilePath)
	backupPrefix := strings.TrimSuffix(filepath.Base(dbFilePath), DatabaseFileExtension) + backupInfix
	entries, readDirErr := os.ReadDir(backupDir)
	if readDirErr != nil {
		return nil, fmt.Errorf("failed to list backups in %q: %w", backupDir, readDirErr)
	}

	var backups []backupFile
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, backupPrefix) || !strings.HasSuffix(name, DatabaseFileExtension) {
			continue
		}
		rawTimestamp := strings.TrimSuffix(strings.TrimPrefix(name, backupPrefix), DatabaseFileExtension)
		// Parsing accepts the fractional seconds of RunTimestampLayout even though flatDateTime lacks them.
		if timestamp, parseErr := time.Parse(flatDateTime, rawTimestamp); parseErr == nil {
			backups = append(backups, backupFile{name: name, timestamp: timestamp})
		}
	}
	slices.SortFunc(backups, func(a, b backupFile) int { return a.timestamp.Compare(b.timestamp) })

	return backups, nil
}
