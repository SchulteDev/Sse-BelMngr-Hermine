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

// Backup writes a consistent snapshot of the database next to it
// (`BelegManager-schultedevbackup-YYYYMMDDhhmmss.db4`) using `VACUUM INTO` and returns the backup's path.
func (s *Store) Backup(ctx context.Context) (string, error) {
	fpWithoutFileEnding := strings.TrimSuffix(s.dbPath, DatabaseFileExtension)
	backupPath := fpWithoutFileEnding + backupInfix + s.now().Format(flatDateTime) + DatabaseFileExtension

	if _, statErr := os.Stat(backupPath); statErr == nil {
		return "", fmt.Errorf("backup file %q already exists: %w", backupPath, os.ErrExist)
	}

	vacuumIntoQuery := "VACUUM INTO " + quoteSQLiteStringLiteral(backupPath)
	if _, vacuumErr := s.db.ExecContext(ctx, vacuumIntoQuery); vacuumErr != nil {
		return "", fmt.Errorf("failed to back up BelegManager database to %q: %w", backupPath, vacuumErr)
	}

	return backupPath, nil
}

func quoteSQLiteStringLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// PruneBackups deletes the oldest backups so that at most keep backups remain. keep <= 0 keeps all backups.
// Only files matching the backup naming pattern with a valid timestamp are considered.
func (s *Store) PruneBackups(ctx context.Context, keep int) error {
	if keep <= 0 {
		return nil
	}

	backups, listErr := listBackups(s.dbPath)
	if listErr != nil {
		return listErr
	}
	if len(backups) <= keep {
		return nil
	}

	var removeErrs []error
	for _, backup := range backups[:len(backups)-keep] {
		backupPath := filepath.Join(filepath.Dir(s.dbPath), backup.name)
		if removeErr := os.Remove(backupPath); removeErr != nil {
			removeErrs = append(removeErrs, fmt.Errorf("failed to remove old backup: %w", removeErr))
			continue
		}
		logctx.From(ctx).DebugContext(ctx, "Removed old backup", slog.String("backup_file", backupPath))
	}

	return errors.Join(removeErrs...)
}

type backupFile struct {
	name      string
	timestamp time.Time
}

// listBackups returns the backups of dbFilePath in its directory, oldest first.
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
		if timestamp, parseErr := time.Parse(flatDateTime, rawTimestamp); parseErr == nil {
			backups = append(backups, backupFile{name: name, timestamp: timestamp})
		}
	}
	slices.SortFunc(backups, func(a, b backupFile) int { return a.timestamp.Compare(b.timestamp) })

	return backups, nil
}
