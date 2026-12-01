package belegmanager

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager/bmtest"
)

func TestOpen(t *testing.T) {
	dataDir := t.TempDir()
	bmtest.CopyEmptyDatabase(t, dataDir)

	store, openErr := Open(t.Context(), dataDir)
	require.NoError(t, openErr)
	require.NotNil(t, store)
	assert.Equal(t, dataDir, store.DataDir())

	require.NoError(t, store.Close())
	assert.Error(t, store.db.PingContext(t.Context()))
}

func TestOpen_pathWithURICharacters(t *testing.T) {
	// SQLite reads the DSN as URI: unescaped, '#' would end the path and '%' start an escape.
	dataDir := filepath.Join(t.TempDir(), "Belege #1 100%")
	require.NoError(t, os.Mkdir(dataDir, 0o700))
	bmtest.CopyEmptyDatabase(t, dataDir)

	store := openStore(t, dataDir)
	backupPath, backupErr := store.Backup(t.Context(), time.Date(2026, 12, 1, 9, 30, 15, 0, time.UTC))

	require.NoError(t, backupErr)
	assert.Equal(t, dataDir, filepath.Dir(backupPath))
	assert.Equal(t, []string{"BelegManager-schultedevbackup-20261201093015.000.db4", DatabaseFileName}, bmtest.DataDirFiles(t, dataDir))
	assert.Equal(t, []string{"Belege #1 100%"}, bmtest.DataDirFiles(t, filepath.Dir(dataDir)), "no database created elsewhere")
}

func Test_sqliteDSN(t *testing.T) {
	dsn, err := sqliteDSN(filepath.Join(t.TempDir(), "a #b?c%d", DatabaseFileName))

	require.NoError(t, err)
	assert.Regexp(t, `^file:///.*/a%20%23b%3Fc%25d/BelegManager\.db4\?_pragma=busy_timeout%285000%29$`, dsn)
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
	bmtest.CopyEmptyDatabase(t, dataDir)
	execOnDatabase(t, dataDir, "UPDATE Property SET propertyValue = '21000' WHERE propertyKey = 'databaseVersion'")

	store, openErr := Open(t.Context(), dataDir)
	require.ErrorIs(t, openErr, ErrUnsupportedDBVersion)
	assert.Nil(t, store)
}

func TestOpen_missingTables(t *testing.T) {
	dataDir := t.TempDir()
	bmtest.CopyEmptyDatabase(t, dataDir)
	execOnDatabase(t, dataDir, "DROP TABLE BmDoc_Person")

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
	execOnDatabase(t, dataDir, "CREATE TABLE Other (id INTEGER)")

	store, openErr := Open(t.Context(), dataDir)

	require.ErrorContains(t, openErr, "failed to read BelegManager database version")
	assert.Nil(t, store)
}

func TestStore_Backup(t *testing.T) {
	// A single quote in the path verifies the quoting of the VACUUM INTO target.
	dataDir := filepath.Join(t.TempDir(), "Max's BelegManager-Daten")
	require.NoError(t, os.Mkdir(dataDir, 0o750))
	bmtest.CopyEmptyDatabase(t, dataDir)
	store := openStore(t, dataDir)
	runAt := time.Date(2026, 12, 1, 9, 30, 15, 123456789, time.UTC)

	backupPath, backupErr := store.Backup(t.Context(), runAt)
	require.NoError(t, backupErr)
	assert.Equal(t, filepath.Join(dataDir, "BelegManager-schultedevbackup-20261201093015.123.db4"), backupPath)

	backupDB, openBackupErr := openSQLiteDB(t.Context(), backupPath)
	require.NoError(t, openBackupErr, "backup must be a valid SQLite database")
	t.Cleanup(func() { assert.NoError(t, backupDB.Close()) })
	require.NoError(t, checkSupportedDBVersion(t.Context(), backupDB), "backup must be a valid BelegManager database")
	require.NoError(t, checkPresupposedTables(t.Context(), backupDB), "backup must be a valid BelegManager database")

	_, secondBackupErr := store.Backup(t.Context(), runAt)
	require.ErrorContains(t, secondBackupErr, "already exists", "an existing backup must not be overwritten")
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
	// Created in non-chronological order, so that sorting by name in the directory listing is not relied upon;
	// names with seconds only are those of older versions.
	backups := []string{
		"BelegManager-schultedevbackup-20261201093015.456.db4",
		"BelegManager-schultedevbackup-20240101000000.db4",
		"BelegManager-schultedevbackup-20261201093015.db4",
		"BelegManager-schultedevbackup-20250601120000.999.db4",
	}
	for _, name := range slices.Concat(unrelatedFiles, backups) {
		require.NoError(t, os.WriteFile(filepath.Join(dataDir, name), []byte("x"), 0o600))
	}

	require.NoError(t, store.PruneBackups(t.Context(), 2))

	for _, name := range unrelatedFiles {
		assert.FileExists(t, filepath.Join(dataDir, name))
	}
	kept := []string{
		"BelegManager-schultedevbackup-20261201093015.db4",
		"BelegManager-schultedevbackup-20261201093015.456.db4",
	}
	assert.NoFileExists(t, filepath.Join(dataDir, "BelegManager-schultedevbackup-20240101000000.db4"))
	assert.NoFileExists(t, filepath.Join(dataDir, "BelegManager-schultedevbackup-20250601120000.999.db4"))
	for _, name := range kept {
		assert.FileExists(t, filepath.Join(dataDir, name))
	}

	require.NoError(t, store.PruneBackups(t.Context(), 1), "milliseconds order backups of the same second")
	assert.NoFileExists(t, filepath.Join(dataDir, kept[0]))
	assert.FileExists(t, filepath.Join(dataDir, kept[1]))

	require.NoError(t, store.PruneBackups(t.Context(), 1), "as many backups as to keep")
	require.NoError(t, store.PruneBackups(t.Context(), 3), "fewer backups than to keep")
	require.NoError(t, store.PruneBackups(t.Context(), 0), "0 keeps all backups")
	assert.FileExists(t, filepath.Join(dataDir, kept[1]))
}

func Test_newBmDocUUID(t *testing.T) {
	bmDocUUID := newBmDocUUID()

	match := regexp.MustCompile(`^\{[0-9a-fA-F-]{36}}$`).MatchString(bmDocUUID)
	require.True(t, match)
}

func execOnDatabase(t *testing.T, dataDir, query string) {
	t.Helper()

	_, execErr := bmtest.OpenDB(t, dataDir).ExecContext(t.Context(), query)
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
