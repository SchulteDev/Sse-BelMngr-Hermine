package hermine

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

const belMngrEmptySqLiteDatabaseFileName = "BelegManager_empty.db4"

func Test_OpenBelegManagerDB(t *testing.T) {
	dbFilePath := copyDatabaseFixture(t, t.TempDir())

	db, openErr := OpenBelegManagerDB(t.Context(), dbFilePath)
	require.NoError(t, openErr)
	require.NotNil(t, db)

	require.NoError(t, db.Close())
	pingErr := db.Ping()
	assert.Error(t, pingErr)
}

func Test_OpenBelegManagerDB_missingFile(t *testing.T) {
	dbFilePath := filepath.Join(t.TempDir(), BelMngrSqLiteDatabaseFileName)

	db, openErr := OpenBelegManagerDB(t.Context(), dbFilePath)
	require.ErrorIs(t, openErr, os.ErrNotExist)
	assert.Nil(t, db)
	assert.NoFileExists(t, dbFilePath, "opening must not create a new database file")
}

func Test_OpenBelegManagerDB_unsupportedVersion(t *testing.T) {
	dbFilePath := copyDatabaseFixture(t, t.TempDir())
	execOnDatabaseFile(t, dbFilePath, "UPDATE Property SET propertyValue = '21000' WHERE propertyKey = 'databaseVersion'")

	db, openErr := OpenBelegManagerDB(t.Context(), dbFilePath)
	require.ErrorIs(t, openErr, ErrUnsupportedDBVersion)
	assert.Nil(t, db)
}

func Test_OpenBelegManagerDB_missingTables(t *testing.T) {
	dbFilePath := copyDatabaseFixture(t, t.TempDir())
	execOnDatabaseFile(t, dbFilePath, "DROP TABLE BmDoc_Person")

	db, openErr := OpenBelegManagerDB(t.Context(), dbFilePath)
	require.ErrorIs(t, openErr, ErrMissingTables)
	assert.Nil(t, db)
}

func Test_BackupBelegManagerDB(t *testing.T) {
	useFakeClock(t, time.Date(2026, 12, 1, 9, 30, 15, 0, time.UTC), 0)
	// A single quote in the path verifies the quoting of the VACUUM INTO target.
	dataDir := filepath.Join(t.TempDir(), "Max's BelegManager-Daten")
	require.NoError(t, os.Mkdir(dataDir, 0o750))
	dbFilePath := copyDatabaseFixture(t, dataDir)

	db, openErr := OpenBelegManagerDB(t.Context(), dbFilePath)
	require.NoError(t, openErr)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	backupPath, backupErr := BackupBelegManagerDB(t.Context(), db, dbFilePath)
	require.NoError(t, backupErr)
	assert.Equal(t, filepath.Join(dataDir, "BelegManager-schultedevbackup-20261201093015.db4"), backupPath)

	backupDB, openBackupErr := OpenBelegManagerDB(t.Context(), backupPath)
	require.NoError(t, openBackupErr, "backup must be a valid BelegManager database")
	t.Cleanup(func() { assert.NoError(t, backupDB.Close()) })
	var version int
	require.NoError(t, backupDB.Get(&version, sseBelMngrDBVersionQuery))
	assert.Equal(t, belMngrSupportedDBVersion, version)

	_, secondBackupErr := BackupBelegManagerDB(t.Context(), db, dbFilePath)
	require.ErrorIs(t, secondBackupErr, os.ErrExist, "an existing backup must not be overwritten")
}

func Test_PruneBelegManagerBackups(t *testing.T) {
	dataDir := t.TempDir()
	dbFilePath := filepath.Join(dataDir, BelMngrSqLiteDatabaseFileName)
	unrelatedFiles := []string{
		BelMngrSqLiteDatabaseFileName,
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

	require.NoError(t, PruneBelegManagerBackups(t.Context(), dbFilePath, 2))

	for _, name := range unrelatedFiles {
		assert.FileExists(t, filepath.Join(dataDir, name))
	}
	assert.NoFileExists(t, filepath.Join(dataDir, "BelegManager-schultedevbackup-20240101000000.db4"))
	assert.NoFileExists(t, filepath.Join(dataDir, "BelegManager-schultedevbackup-20250601120000.db4"))
	assert.FileExists(t, filepath.Join(dataDir, "BelegManager-schultedevbackup-20251231235959.db4"))
	assert.FileExists(t, filepath.Join(dataDir, "BelegManager-schultedevbackup-20261201093015.db4"))

	require.NoError(t, PruneBelegManagerBackups(t.Context(), dbFilePath, 0), "0 keeps all backups")
	assert.FileExists(t, filepath.Join(dataDir, "BelegManager-schultedevbackup-20251231235959.db4"))
	assert.FileExists(t, filepath.Join(dataDir, "BelegManager-schultedevbackup-20261201093015.db4"))
}

func Test_newBmDocUuid(t *testing.T) {
	bmDocUUID := newBmDocUUID()

	match := regexp.MustCompile(`^\{[0-9a-fA-F-]{36}}$`).MatchString(bmDocUUID)
	require.True(t, match)
}

// copyDatabaseFixture copies the empty BelegManager database into dir and returns the copy's path.
func copyDatabaseFixture(t *testing.T, dir string) string {
	t.Helper()

	content, readErr := os.ReadFile(filepath.Join(testDataDirectoryName, belMngrEmptySqLiteDatabaseFileName))
	require.NoError(t, readErr)
	copiedDBPath := filepath.Join(dir, BelMngrSqLiteDatabaseFileName)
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

// useFakeClock replaces the package clock by one starting at start and advancing by step per call.
// Tests using it must not run in parallel.
func useFakeClock(t *testing.T, start time.Time, step time.Duration) {
	t.Helper()

	current := start.Add(-step)
	now = func() time.Time {
		current = current.Add(step)
		return current
	}
	t.Cleanup(func() { now = time.Now })
}
