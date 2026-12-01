// Package belegmanager reads and writes the SQLite database and the data directory of the
// "SteuerSparErklärung BelegManager" desktop app. The database schema is owned by that app;
// this package only writes what the app itself would write.
package belegmanager

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite" // Imported for usage with sqlx, which relies on a database driver

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

const (
	// DatabaseFileExtension is the file extension of BelegManager databases.
	DatabaseFileExtension = ".db4"
	// DatabaseFileName is the name of the BelegManager database within the data directory.
	DatabaseFileName = "BelegManager" + DatabaseFileExtension
	// RunTimestampLayout is the time layout in the names of the files a run writes (database backup, CSV import
	// log), e.g. 20261201093015.123. Milliseconds keep the names of consecutive runs apart.
	RunTimestampLayout = "20060102150405.000"

	supportedDBVersion      = 22003
	flatDateTime            = "20060102150405"
	tablesExistQuery        = "SELECT name FROM sqlite_master WHERE type = 'table' AND name IN ('BmDoc_Asset', 'BmDoc_Beleg', 'BmDoc_Kategorie', 'BmDoc_LinkTable', 'BmDoc_Person','BmDoc_Steuerfall')"
	presupposedTableCount   = 6
	dbVersionQuery          = "SELECT propertyValue FROM Property WHERE propertyKey = 'databaseVersion'"
	sqliteBusyTimeoutMillis = 5000
)

var (
	// ErrUnsupportedDBVersion is returned when the BelegManager database has a schema version this tool does not support.
	ErrUnsupportedDBVersion = errors.New("unsupported BelegManager database version")
	// ErrMissingTables is returned when the BelegManager database lacks tables this tool relies on.
	ErrMissingTables = errors.New("BelegManager database tables missing")
)

// Store gives access to a BelegManager data directory and its database.
type Store struct {
	db *sqlx.DB
	// root confines the writes of copied files and the removal of backups to the data directory.
	root    *os.Root
	dataDir string
	dbPath  string
	// now is the clock used for timestamps and generated file names; tests may replace it.
	now func() time.Time
}

// Open opens the BelegManager database in dataDir and verifies that its schema is supported.
func Open(ctx context.Context, dataDir string) (*Store, error) {
	dbPath := filepath.Join(dataDir, DatabaseFileName)
	if _, statErr := os.Stat(dbPath); statErr != nil {
		return nil, fmt.Errorf("BelegManager database file %q not accessible: %w", dbPath, statErr)
	}

	db, openErr := openSQLiteDB(ctx, dbPath)
	if openErr != nil {
		return nil, openErr
	}

	if versionErr := checkSupportedDBVersion(ctx, db); versionErr != nil {
		return nil, errors.Join(versionErr, db.Close())
	}
	if tablesErr := checkPresupposedTables(ctx, db); tablesErr != nil {
		return nil, errors.Join(tablesErr, db.Close())
	}

	root, rootErr := os.OpenRoot(dataDir)
	if rootErr != nil {
		return nil, errors.Join(fmt.Errorf("failed to open BelegManager data directory: %w", rootErr), db.Close())
	}

	return &Store{db: db, root: root, dataDir: dataDir, dbPath: dbPath, now: time.Now}, nil
}

// Close closes the database and the data directory.
func (s *Store) Close() error {
	return errors.Join(s.db.Close(), s.root.Close())
}

// DataDir returns the BelegManager data directory.
func (s *Store) DataDir() string {
	return s.dataDir
}

func openSQLiteDB(ctx context.Context, dbFilePath string) (*sqlx.DB, error) {
	dsn, dsnErr := sqliteDSN(dbFilePath)
	if dsnErr != nil {
		return nil, fmt.Errorf("failed to open SQLite database %q: %w", dbFilePath, dsnErr)
	}
	sqliteDB, openErr := sqlx.Open("sqlite", dsn)
	if openErr != nil {
		return nil, fmt.Errorf("failed to open SQLite database %q: %w", dbFilePath, openErr)
	}
	if pingErr := sqliteDB.PingContext(ctx); pingErr != nil {
		return nil, errors.Join(fmt.Errorf("failed to connect to SQLite database %q: %w", dbFilePath, pingErr), sqliteDB.Close())
	}
	logctx.From(ctx).DebugContext(ctx, "Opened SQLite database", slog.String("db_file", dbFilePath))

	return sqliteDB, nil
}

// sqliteDSN returns the SQLite URI for the database file dbFilePath, with characters such as '#', '?' and '%'
// in the path escaped. On Windows the URI path is /C:/..., which SQLite opens as C:/....
func sqliteDSN(dbFilePath string) (string, error) {
	absPath, err := filepath.Abs(dbFilePath)
	if err != nil {
		return "", err
	}
	dsn := url.URL{
		Scheme:   "file",
		Path:     "/" + strings.TrimPrefix(filepath.ToSlash(absPath), "/"),
		RawQuery: url.Values{"_pragma": {fmt.Sprintf("busy_timeout(%d)", sqliteBusyTimeoutMillis)}}.Encode(),
	}

	return dsn.String(), nil
}

func checkSupportedDBVersion(ctx context.Context, db *sqlx.DB) error {
	var v int
	if queryErr := db.QueryRowContext(ctx, dbVersionQuery).Scan(&v); queryErr != nil {
		return fmt.Errorf("failed to read BelegManager database version: %w", queryErr)
	}
	logctx.From(ctx).Log(ctx, logctx.LevelTrace, "Read BelegManager database schema version", slog.Int("version", v))

	if v != supportedDBVersion {
		return fmt.Errorf("%w: %d, supported: %d", ErrUnsupportedDBVersion, v, supportedDBVersion)
	}

	return nil
}

func checkPresupposedTables(ctx context.Context, db *sqlx.DB) error {
	var presupposedTables []string
	if queryErr := db.SelectContext(ctx, &presupposedTables, tablesExistQuery); queryErr != nil {
		return fmt.Errorf("failed to read BelegManager database tables: %w", queryErr)
	}
	if len(presupposedTables) != presupposedTableCount {
		return fmt.Errorf("%w: present are only %v", ErrMissingTables, presupposedTables)
	}

	return nil
}

func newBmDocUUID() string {
	return fmt.Sprintf("{%s}", uuid.New())
}
