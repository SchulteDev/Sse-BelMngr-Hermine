package belegmanager

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const emptyDatabaseFixtureFileName = "BelegManager_empty.db4"

func TestOpen(t *testing.T) {
	dataDir := t.TempDir()
	copyDatabaseFixture(t, dataDir)

	store, openErr := Open(t.Context(), dataDir)
	require.NoError(t, openErr)
	require.NotNil(t, store)
	assert.Equal(t, dataDir, store.DataDir())

	require.NoError(t, store.Close())
	assert.Error(t, store.db.PingContext(t.Context()))
}

func TestOpen_missingFile(t *testing.T) {
	dataDir := t.TempDir()

	store, openErr := Open(t.Context(), dataDir)
	require.ErrorIs(t, openErr, os.ErrNotExist)
	assert.Nil(t, store)
	assert.NoFileExists(t, filepath.Join(dataDir, DatabaseFileName), "opening must not create a new database file")
}

func TestOpen_unsupportedVersion(t *testing.T) {
	dataDir := t.TempDir()
	dbFilePath := copyDatabaseFixture(t, dataDir)
	execOnDatabaseFile(t, dbFilePath, "UPDATE Property SET propertyValue = '21000' WHERE propertyKey = 'databaseVersion'")

	store, openErr := Open(t.Context(), dataDir)
	require.ErrorIs(t, openErr, ErrUnsupportedDBVersion)
	assert.Nil(t, store)
}

func TestOpen_missingTables(t *testing.T) {
	dataDir := t.TempDir()
	dbFilePath := copyDatabaseFixture(t, dataDir)
	execOnDatabaseFile(t, dbFilePath, "DROP TABLE BmDoc_Person")

	store, openErr := Open(t.Context(), dataDir)
	require.ErrorIs(t, openErr, ErrMissingTables)
	assert.Nil(t, store)
}

func TestOpen_notADatabase(t *testing.T) {
	dataDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dataDir, DatabaseFileName), []byte("not a database"), 0o600))

	store, openErr := Open(t.Context(), dataDir)

	require.ErrorContains(t, openErr, "failed to connect to SQLite database")
	assert.Nil(t, store)
}

func TestOpen_notABelegManagerDatabase(t *testing.T) {
	dataDir := t.TempDir()
	execOnDatabaseFile(t, filepath.Join(dataDir, DatabaseFileName), "CREATE TABLE Other (id INTEGER)")

	store, openErr := Open(t.Context(), dataDir)

	require.ErrorContains(t, openErr, "failed to read BelegManager database version")
	assert.Nil(t, store)
}

func TestStore_Backup(t *testing.T) {
	// A single quote in the path verifies the quoting of the VACUUM INTO target.
	dataDir := filepath.Join(t.TempDir(), "Max's BelegManager-Daten")
	require.NoError(t, os.Mkdir(dataDir, 0o750))
	copyDatabaseFixture(t, dataDir)
	store := openStore(t, dataDir)
	store.now = fakeClock(time.Date(2026, 12, 1, 9, 30, 15, 0, time.UTC), 0)

	backupPath, backupErr := store.Backup(t.Context())
	require.NoError(t, backupErr)
	assert.Equal(t, filepath.Join(dataDir, "BelegManager-schultedevbackup-20261201093015.db4"), backupPath)

	backupDB, openBackupErr := openSQLiteDB(t.Context(), backupPath)
	require.NoError(t, openBackupErr, "backup must be a valid SQLite database")
	t.Cleanup(func() { assert.NoError(t, backupDB.Close()) })
	require.NoError(t, checkSupportedDBVersion(t.Context(), backupDB), "backup must be a valid BelegManager database")
	require.NoError(t, checkPresupposedTables(t.Context(), backupDB), "backup must be a valid BelegManager database")

	_, secondBackupErr := store.Backup(t.Context())
	require.ErrorIs(t, secondBackupErr, os.ErrExist, "an existing backup must not be overwritten")
}

func TestStore_PruneBackups(t *testing.T) {
	dataDir := t.TempDir()
	root, rootErr := os.OpenRoot(dataDir)
	require.NoError(t, rootErr)
	t.Cleanup(func() { assert.NoError(t, root.Close()) })
	store := &Store{root: root, dataDir: dataDir, dbPath: filepath.Join(dataDir, DatabaseFileName), now: time.Now}
	unrelatedFiles := []string{
		DatabaseFileName,
		"BelegManager-schultedevbackup-notatimestamp.db4",
		"BelegManager-schultedevbackup-20200101000000.txt",
		"Other-schultedevbackup-20200101000000.db4",
	}
	// Created in non-chronological order, so that sorting by name in the directory listing is not relied upon.
	backups := []string{
		"BelegManager-schultedevbackup-20251231235959.db4",
		"BelegManager-schultedevbackup-20240101000000.db4",
		"BelegManager-schultedevbackup-20261201093015.db4",
		"BelegManager-schultedevbackup-20250601120000.db4",
	}
	for _, name := range slices.Concat(unrelatedFiles, backups) {
		require.NoError(t, os.WriteFile(filepath.Join(dataDir, name), []byte("x"), 0o600))
	}

	require.NoError(t, store.PruneBackups(t.Context(), 2))

	for _, name := range unrelatedFiles {
		assert.FileExists(t, filepath.Join(dataDir, name))
	}
	assert.NoFileExists(t, filepath.Join(dataDir, "BelegManager-schultedevbackup-20240101000000.db4"))
	assert.NoFileExists(t, filepath.Join(dataDir, "BelegManager-schultedevbackup-20250601120000.db4"))
	assert.FileExists(t, filepath.Join(dataDir, "BelegManager-schultedevbackup-20251231235959.db4"))
	assert.FileExists(t, filepath.Join(dataDir, "BelegManager-schultedevbackup-20261201093015.db4"))

	require.NoError(t, store.PruneBackups(t.Context(), 2), "as many backups as to keep")
	require.NoError(t, store.PruneBackups(t.Context(), 3), "fewer backups than to keep")
	require.NoError(t, store.PruneBackups(t.Context(), 0), "0 keeps all backups")
	assert.FileExists(t, filepath.Join(dataDir, "BelegManager-schultedevbackup-20251231235959.db4"))
	assert.FileExists(t, filepath.Join(dataDir, "BelegManager-schultedevbackup-20261201093015.db4"))
}

func Test_newBmDocUUID(t *testing.T) {
	bmDocUUID := newBmDocUUID()

	match := regexp.MustCompile(`^\{[0-9a-fA-F-]{36}}$`).MatchString(bmDocUUID)
	require.True(t, match)
}

// copyDatabaseFixture copies the empty BelegManager database into dir and returns the copy's path.
func copyDatabaseFixture(t *testing.T, dir string) string {
	t.Helper()

	content, readErr := os.ReadFile(filepath.Join("testdata", emptyDatabaseFixtureFileName))
	require.NoError(t, readErr)
	copiedDBPath := filepath.Join(dir, DatabaseFileName)
	require.NoError(t, os.WriteFile(copiedDBPath, content, 0o600))

	return copiedDBPath
}

func execOnDatabaseFile(t *testing.T, dbFilePath, query string) {
	t.Helper()

	db, openErr := sqlx.Open("sqlite", "file:"+dbFilePath)
	require.NoError(t, openErr)
	defer func() {
		require.NoError(t, db.Close())
	}()
	_, execErr := db.ExecContext(t.Context(), query)
	require.NoError(t, execErr)
}

// openStore opens the BelegManager database in dataDir and closes it at the end of the test.
func openStore(t *testing.T, dataDir string) *Store {
	t.Helper()

	store, openErr := Open(t.Context(), dataDir)
	require.NoError(t, openErr)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })

	return store
}

// fakeClock returns a clock starting at start and advancing by step per call.
func fakeClock(start time.Time, step time.Duration) func() time.Time {
	current := start.Add(-step)
	return func() time.Time {
		current = current.Add(step)
		return current
	}
}
