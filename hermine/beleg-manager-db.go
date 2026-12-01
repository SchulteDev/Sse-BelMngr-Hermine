package hermine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	log "github.com/sirupsen/logrus"
	_ "modernc.org/sqlite" // Imported for usage with sqlx, which relies on a database driver
)

const (
	BelMngrSqLiteDatabaseFileEnding = ".db4"
	BelMngrSqLiteDatabaseFileName   = "BelegManager" + BelMngrSqLiteDatabaseFileEnding
	belMngrSupportedDBVersion       = 22003
	belMngrBackupInfix              = "-schultedevbackup-"
	flatDateTime                    = "20060102150405"
	sseBelMngrTablesExistQuery      = "SELECT name FROM sqlite_master WHERE type = 'table' AND name IN ('BmDoc_Asset', 'BmDoc_Beleg', 'BmDoc_Kategorie', 'BmDoc_LinkTable', 'BmDoc_Person','BmDoc_Steuerfall')"
	sseBelMngrPresupposedTableCount = 6
	sseBelMngrDBVersionQuery        = "SELECT propertyValue FROM Property WHERE propertyKey = 'databaseVersion'"
	sqliteBusyTimeoutMillis         = 5000
)

var (
	// ErrUnsupportedDBVersion is returned when the BelegManager database has a schema version this tool does not support.
	ErrUnsupportedDBVersion = errors.New("unsupported BelegManager database version")
	// ErrMissingTables is returned when the BelegManager database lacks tables this tool relies on.
	ErrMissingTables = errors.New("BelegManager database tables missing")
)

// now is the clock used for timestamps and generated file names; tests may replace it.
var now = time.Now //nolint:gochecknoglobals // test seam for a deterministic clock

// OpenBelegManagerDB opens the BelegManager SQLite database at dbFilePath and verifies that its schema is supported.
func OpenBelegManagerDB(ctx context.Context, dbFilePath string) (*sqlx.DB, error) {
	if _, statErr := os.Stat(dbFilePath); statErr != nil {
		return nil, fmt.Errorf("BelegManager database file %q not accessible: %w", dbFilePath, statErr)
	}

	db, openErr := openSqLiteDB(ctx, dbFilePath)
	if openErr != nil {
		return nil, openErr
	}

	if versionErr := checkSupportedBelegManagerDBVersion(ctx, db); versionErr != nil {
		CloseDB(db)
		return nil, versionErr
	}
	if tablesErr := checkPresupposedTables(ctx, db); tablesErr != nil {
		CloseDB(db)
		return nil, tablesErr
	}

	return db, nil
}

func openSqLiteDB(ctx context.Context, dbFilePath string) (*sqlx.DB, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(%d)", dbFilePath, sqliteBusyTimeoutMillis)
	sqliteDB, openErr := sqlx.Open("sqlite", dsn)
	if openErr != nil {
		return nil, fmt.Errorf("failed to open SQLite database %q: %w", dbFilePath, openErr)
	}
	if pingErr := sqliteDB.PingContext(ctx); pingErr != nil {
		CloseDB(sqliteDB)
		return nil, fmt.Errorf("failed to connect to SQLite database %q: %w", dbFilePath, pingErr)
	}
	log.WithField("db_file", dbFilePath).Debug("Opened SQLite database")

	return sqliteDB, nil
}

func checkSupportedBelegManagerDBVersion(ctx context.Context, db *sqlx.DB) error {
	var v int
	if queryErr := db.QueryRowContext(ctx, sseBelMngrDBVersionQuery).Scan(&v); queryErr != nil {
		return fmt.Errorf("failed to read BelegManager database version: %w", queryErr)
	}
	log.Tracef("BelegManager database schema version: %d", v)

	if v != belMngrSupportedDBVersion {
		return fmt.Errorf("%w: %d, supported: %d", ErrUnsupportedDBVersion, v, belMngrSupportedDBVersion)
	}

	return nil
}

func checkPresupposedTables(ctx context.Context, db *sqlx.DB) error {
	var presupposedTables []string
	if queryErr := db.SelectContext(ctx, &presupposedTables, sseBelMngrTablesExistQuery); queryErr != nil {
		return fmt.Errorf("failed to read BelegManager database tables: %w", queryErr)
	}
	if len(presupposedTables) != sseBelMngrPresupposedTableCount {
		return fmt.Errorf("%w: present are only %v", ErrMissingTables, presupposedTables)
	}

	return nil
}

func CloseDB(db *sqlx.DB) {
	if err := db.Close(); err != nil {
		log.WithError(err).Debug("Failed to close database")
	}
}

// BackupBelegManagerDB writes a consistent snapshot of the opened database next to dbFilePath
// (`BelegManager-schultedevbackup-YYYYMMDDhhmmss.db4`) using `VACUUM INTO` and returns the backup's path.
func BackupBelegManagerDB(ctx context.Context, db *sqlx.DB, dbFilePath string) (string, error) {
	fpWithoutFileEnding := strings.TrimSuffix(dbFilePath, BelMngrSqLiteDatabaseFileEnding)
	backupPath := fpWithoutFileEnding + belMngrBackupInfix + now().Format(flatDateTime) + BelMngrSqLiteDatabaseFileEnding

	if _, statErr := os.Stat(backupPath); statErr == nil {
		return "", fmt.Errorf("backup file %q already exists: %w", backupPath, os.ErrExist)
	}

	vacuumIntoQuery := "VACUUM INTO " + quoteSQLiteStringLiteral(backupPath)
	if _, vacuumErr := db.ExecContext(ctx, vacuumIntoQuery); vacuumErr != nil {
		return "", fmt.Errorf("failed to back up BelegManager database to %q: %w", backupPath, vacuumErr)
	}
	log.WithField("backup_file", backupPath).Debug("Backed up BelegManager database")

	return backupPath, nil
}

func quoteSQLiteStringLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// PruneBelegManagerBackups deletes the oldest backups of dbFilePath so that at most keep backups remain.
// keep <= 0 keeps all backups. Only files matching the backup naming pattern with a valid timestamp are considered.
func PruneBelegManagerBackups(dbFilePath string, keep int) error {
	if keep <= 0 {
		return nil
	}

	backupDir := filepath.Dir(dbFilePath)
	backups, listErr := listBackups(dbFilePath)
	if listErr != nil {
		return listErr
	}
	if len(backups) <= keep {
		return nil
	}

	var removeErrs []error
	for _, backup := range backups[:len(backups)-keep] {
		backupPath := filepath.Join(backupDir, backup.name)
		if removeErr := os.Remove(backupPath); removeErr != nil {
			removeErrs = append(removeErrs, fmt.Errorf("failed to remove old backup: %w", removeErr))
			continue
		}
		log.WithField("backup_file", backupPath).Debug("Removed old backup")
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
	backupPrefix := strings.TrimSuffix(filepath.Base(dbFilePath), BelMngrSqLiteDatabaseFileEnding) + belMngrBackupInfix
	entries, readDirErr := os.ReadDir(backupDir)
	if readDirErr != nil {
		return nil, fmt.Errorf("failed to list backups in %q: %w", backupDir, readDirErr)
	}

	var backups []backupFile
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, backupPrefix) || !strings.HasSuffix(name, BelMngrSqLiteDatabaseFileEnding) {
			continue
		}
		rawTimestamp := strings.TrimSuffix(strings.TrimPrefix(name, backupPrefix), BelMngrSqLiteDatabaseFileEnding)
		if timestamp, parseErr := time.Parse(flatDateTime, rawTimestamp); parseErr == nil {
			backups = append(backups, backupFile{name: name, timestamp: timestamp})
		}
	}
	slices.SortFunc(backups, func(a, b backupFile) int { return a.timestamp.Compare(b.timestamp) })

	return backups, nil
}

func newBmDocUUID() string {
	rawUUID := uuid.New()
	return fmt.Sprintf("{%s}", rawUUID)
}
