package belegmanager

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager/bmtest"
)

var errInjected = errors.New("injected database failure")

type failingQueryer struct {
	q          queryer
	succeeding int
	calls      int
}

func (f *failingQueryer) SelectContext(ctx context.Context, dest any, query string, args ...any) error {
	if err := f.next(); err != nil {
		return err
	}

	return f.q.SelectContext(ctx, dest, query, args...)
}

func (f *failingQueryer) GetContext(ctx context.Context, dest any, query string, args ...any) error {
	if err := f.next(); err != nil {
		return err
	}

	return f.q.GetContext(ctx, dest, query, args...)
}

func (f *failingQueryer) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if err := f.next(); err != nil {
		return nil, err
	}

	return f.q.ExecContext(ctx, query, args...)
}

func (f *failingQueryer) next() error {
	f.calls++
	if f.calls > f.succeeding {
		return errInjected
	}

	return nil
}

// TestStore_Import_databaseFailureLeavesNothingBehind lets every database call of an import fail in turn.
func TestStore_Import_databaseFailureLeavesNothingBehind(t *testing.T) {
	const content = "invoice content"
	scenarios := []struct {
		name  string
		given func(t *testing.T, store *Store)
	}{
		{name: "new file", given: func(*testing.T, *Store) {}},
		{name: "file name taken by another file", given: func(t *testing.T, store *Store) {
			t.Helper()
			_, err := store.Import(t.Context(), writeFileToImport(t, "other content"), testBelegData())
			require.NoError(t, err)
		}},
		{name: "unassigned asset", given: func(t *testing.T, store *Store) {
			t.Helper()
			insertUnassignedAsset(t, store, testFileName)
		}},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			for succeeding := 0; ; succeeding++ {
				dataDir := t.TempDir()
				bmtest.CopyEmptyDatabase(t, dataDir)
				store := openStore(t, dataDir)
				scenario.given(t, store)
				tablesBefore, filesBefore := bmtest.DumpBmDocTables(t, store.db), bmtest.DataDirFiles(t, dataDir)
				failing := failDatabaseAfter(store, succeeding)

				beleg, err := store.Import(t.Context(), writeFileToImport(t, content), testBelegData())
				if err == nil {
					require.Positive(t, succeeding, "the import must use the database")
					require.Equal(t, succeeding, failing.calls, "the import succeeds once no call fails")
					break
				}

				require.ErrorIs(t, err, errInjected, "after %d successful calls", succeeding)
				assert.Nil(t, beleg)
				assert.Equal(t, tablesBefore, bmtest.DumpBmDocTables(t, store.db), "after %d successful calls", succeeding)
				assert.Equal(t, filesBefore, bmtest.DataDirFiles(t, dataDir), "after %d successful calls", succeeding)
			}
		})
	}
}

// failDatabaseAfter lets the store's database calls fail after the given number of successful ones.
func failDatabaseAfter(store *Store, succeeding int) *failingQueryer {
	failing := &failingQueryer{succeeding: succeeding}
	store.wrapQueryer = func(q queryer) queryer {
		failing.q = q
		return failing
	}

	return failing
}

func TestStore_FindImported_databaseFailure(t *testing.T) {
	dataDir := t.TempDir()
	bmtest.CopyEmptyDatabase(t, dataDir)
	store := openStore(t, dataDir)
	filePath := writeFileToImport(t, "invoice content")
	imported, importErr := store.Import(t.Context(), filePath, testBelegData())
	require.NoError(t, importErr)

	for succeeding := 0; ; succeeding++ {
		failing := failDatabaseAfter(store, succeeding)

		beleg, err := store.FindImported(t.Context(), filePath)
		if err == nil {
			require.Equal(t, succeeding, failing.calls, "the lookup succeeds once no call fails")
			require.NotNil(t, beleg)
			assert.Equal(t, imported.ID, beleg.ID)
			break
		}

		require.ErrorIs(t, err, errInjected, "after %d successful calls", succeeding)
		assert.Nil(t, beleg)
	}
}

func TestStore_Backup_failure(t *testing.T) {
	dataDir := t.TempDir()
	bmtest.CopyEmptyDatabase(t, dataDir)
	store := openStore(t, dataDir)
	require.NoError(t, store.db.Close())

	backupPath, err := store.Backup(t.Context(), time.Now())

	require.ErrorContains(t, err, "failed to back up BelegManager database")
	assert.Empty(t, backupPath)
	assert.Equal(t, []string{DatabaseFileName}, bmtest.DataDirFiles(t, dataDir))
}

func TestStore_PruneBackups_failures(t *testing.T) {
	t.Run("data directory not readable", func(t *testing.T) {
		dataDir := filepath.Join(t.TempDir(), "missing")
		store := &Store{dataDir: dataDir, dbPath: filepath.Join(dataDir, DatabaseFileName), dbLock: make(chan struct{}, 1)}

		require.ErrorIs(t, store.PruneBackups(t.Context(), 1), os.ErrNotExist)
	})

	t.Run("backups not removable", func(t *testing.T) {
		dataDir := t.TempDir()
		backups := []string{"BelegManager-schultedevbackup-20240101000000.db4", "BelegManager-schultedevbackup-20250101000000.db4"}
		for _, name := range backups {
			require.NoError(t, os.WriteFile(filepath.Join(dataDir, name), []byte("x"), 0o600))
		}
		root, rootErr := os.OpenRoot(dataDir)
		require.NoError(t, rootErr)
		require.NoError(t, root.Close()) // every removal through the closed root fails
		store := &Store{root: root, dataDir: dataDir, dbPath: filepath.Join(dataDir, DatabaseFileName), dbLock: make(chan struct{}, 1)}

		err := store.PruneBackups(t.Context(), 1)

		require.ErrorContains(t, err, "failed to remove old backup")
		assert.Equal(t, backups, bmtest.DataDirFiles(t, dataDir))
	})
}

func TestStore_Import_beginFails(t *testing.T) {
	dataDir := t.TempDir()
	bmtest.CopyEmptyDatabase(t, dataDir)
	store := openStore(t, dataDir)
	require.NoError(t, store.db.Close())

	beleg, err := store.Import(t.Context(), writeFileToImport(t, "invoice content"), testBelegData())

	require.ErrorContains(t, err, "failed to begin database transaction")
	assert.Nil(t, beleg)
	assert.Equal(t, []string{DatabaseFileName}, bmtest.DataDirFiles(t, dataDir))
}

func TestStore_waitsForTheDatabase(t *testing.T) {
	dataDir := t.TempDir()
	bmtest.CopyEmptyDatabase(t, dataDir)
	store := openStore(t, dataDir)
	filePath := writeFileToImport(t, "invoice content")
	store.dbLock <- struct{}{} // another goroutine holds the database
	errStopped := errors.New("stopped")
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(errStopped)

	_, findErr := store.FindImported(ctx, filePath)
	_, importErr := store.Import(ctx, filePath, testBelegData())
	_, backupErr := store.Backup(ctx, time.Now())
	pruneErr := store.PruneBackups(ctx, 1)

	for _, err := range []error{findErr, importErr, backupErr, pruneErr} {
		require.ErrorIs(t, err, errStopped)
		require.ErrorContains(t, err, "waiting for the database")
	}
	assert.Empty(t, bmtest.DumpBmDocTables(t, store.db)["BmDoc_Beleg"])
	assert.Equal(t, []string{DatabaseFileName}, bmtest.DataDirFiles(t, dataDir))
}

func TestTx_rollback_reportsCopiesItCannotRemove(t *testing.T) {
	dataDir := t.TempDir()
	bmtest.CopyEmptyDatabase(t, dataDir)
	store := openStore(t, dataDir)
	importTx, beginErr := store.begin(t.Context())
	require.NoError(t, beginErr)
	_, importErr := importTx.importBeleg(t.Context(), writeFileToImport(t, "invoice content"), testBelegData())
	require.NoError(t, importErr)
	require.NoError(t, os.Remove(filepath.Join(dataDir, testFileName)))

	err := importTx.rollback()

	require.ErrorIs(t, err, os.ErrNotExist)
	require.ErrorContains(t, err, "failed to remove copied file")
	assert.Empty(t, bmtest.DumpBmDocTables(t, store.db)["BmDoc_Beleg"], "the database is rolled back nevertheless")
}

func Test_sameContent_existingFileNotAccessible(t *testing.T) {
	dataDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dataDir, "file.pdf"), []byte("content"), 0o600))

	// os.Root refuses a name that escapes the data directory on every OS ("file.pdf/x" is ErrNotExist on Windows).
	same, err := sameContent(openRoot(t, dataDir), "../file.pdf", nil, int64(len("content")))

	require.ErrorContains(t, err, "failed to check for file ../file.pdf in the data directory")
	assert.False(t, same)
}
