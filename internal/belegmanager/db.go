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
	_ "modernc.org/sqlite" // database driver for sqlx

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

const (
	databaseFileExtension = ".db4"
	DatabaseFileName      = "BelegManager" + databaseFileExtension
	// RunTimestampLayout names a run's backup and CSV log; milliseconds keep the names of consecutive runs apart.
	RunTimestampLayout = "20060102150405.000"

	supportedDBVersion      = 22003
	flatDateTime            = "20060102150405"
	tablesExistQuery        = "SELECT name FROM sqlite_master WHERE type = 'table' AND name IN ('BmDoc_Asset', 'BmDoc_Beleg', 'BmDoc_Kategorie', 'BmDoc_LinkTable', 'BmDoc_Person','BmDoc_Steuerfall')"
	presupposedTableCount   = 6
	dbVersionQuery          = "SELECT propertyValue FROM Property WHERE propertyKey = 'databaseVersion'"
	sqliteBusyTimeoutMillis = 5000
)

var (
	errUnsupportedDBVersion = errors.New("unsupported BelegManager database version")
	errMissingTables        = errors.New("BelegManager database tables missing")
)

// Store is safe for concurrent use; it serializes its database access.
type Store struct {
	db *sqlx.DB
	// root confines the writes of copied files and the removal of backups to the data directory.
	root    *os.Root
	dataDir string
	dbPath  string
	// now is a field so that tests can replace the clock.
	now func() time.Time
	// dbLock is a one-slot semaphore: SQLite has a single writer.
	dbLock chan struct{}
	// wrapQueryer lets tests inject database failures; nil in production.
	wrapQueryer func(queryer) queryer
}

// Open fails unless the database has the supported schema version and tables.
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

	return &Store{db: db, root: root, dataDir: dataDir, dbPath: dbPath, now: time.Now, dbLock: make(chan struct{}, 1)}, nil
}

func (s *Store) Close() error {
	return errors.Join(s.db.Close(), s.root.Close())
}

func (s *Store) DataDir() string {
	return s.dataDir
}

func (s *Store) lockDB(ctx context.Context) error {
	select {
	case s.dbLock <- struct{}{}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("waiting for the database: %w", context.Cause(ctx))
	}
}

func (s *Store) unlockDB() {
	<-s.dbLock
}

func (s *Store) repository(q queryer) *repository {
	if s.wrapQueryer != nil {
		q = s.wrapQueryer(q)
	}

	return newRepository(q, s.now)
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

// sqliteDSN escapes '#', '?' and '%' in the path; on Windows the URI path /C:/... opens C:/....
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
	logctx.From(ctx).DebugContext(ctx, "Read BelegManager database schema version", slog.Int("version", v))

	if v != supportedDBVersion {
		return fmt.Errorf("%w: %d, supported: %d", errUnsupportedDBVersion, v, supportedDBVersion)
	}

	return nil
}

func checkPresupposedTables(ctx context.Context, db *sqlx.DB) error {
	var presupposedTables []string
	if queryErr := db.SelectContext(ctx, &presupposedTables, tablesExistQuery); queryErr != nil {
		return fmt.Errorf("failed to read BelegManager database tables: %w", queryErr)
	}
	if len(presupposedTables) != presupposedTableCount {
		return fmt.Errorf("%w: present are only %v", errMissingTables, presupposedTables)
	}

	return nil
}

func newBmDocUUID() string {
	return fmt.Sprintf("{%s}", uuid.New())
}
