package belegmanager

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errInjected = errors.New("injected database failure")

// failingQueryer passes the first succeeding calls on to q and fails every later call with errInjected.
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

// TestTx_databaseFailureLeavesNothingBehind lets every database call of an import fail in turn: the import must
// report the failure, and the rollback must leave the database and the data directory as they were.
func TestTx_databaseFailureLeavesNothingBehind(t *testing.T) {
	const content = "invoice content"
	scenarios := []struct {
		name string
		// given prepares the data directory before the import under test.
		given func(t *testing.T, store *Store)
	}{
		{name: "new file", given: func(*testing.T, *Store) {}},
		{name: "re-import of an imported file", given: func(t *testing.T, store *Store) {
			t.Helper()
			_, err := importInTx(t, store, writeFileToImport(t, content), testBelegData())
			require.NoError(t, err)
		}},
		{name: "re-import of an unassigned asset", given: func(t *testing.T, store *Store) {
			t.Helper()
			beleg, err := importInTx(t, store, writeFileToImport(t, content), testBelegData())
			require.NoError(t, err)
			_, execErr := store.db.ExecContext(t.Context(), "DELETE FROM BmDoc_LinkTable WHERE targetUuid = ?", beleg.UUID)
			require.NoError(t, execErr)
		}},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			for succeeding := 0; ; succeeding++ {
				dataDir := t.TempDir()
				copyDatabaseFixture(t, dataDir)
				store := openStore(t, dataDir)
				scenario.given(t, store)
				tablesBefore, filesBefore := dumpBmDocTables(t, store), dataDirFileNames(t, dataDir)

				calls, err := importWithFailingDatabase(t, store, writeFileToImport(t, content), succeeding)
				if err == nil {
					require.Positive(t, succeeding, "the import must use the database")
					require.Equal(t, succeeding, calls, "the import succeeds once no call fails")
					break
				}

				require.ErrorIs(t, err, errInjected, "after %d successful calls", succeeding)
				assert.Equal(t, tablesBefore, dumpBmDocTables(t, store), "after %d successful calls", succeeding)
				assert.Equal(t, filesBefore, dataDirFileNames(t, dataDir), "after %d successful calls", succeeding)
			}
		})
	}
}

// importWithFailingDatabase imports filePath like importInTx, but only the first succeeding database calls
// succeed. It returns the number of database calls and the error of the import; on error it rolls back.
func importWithFailingDatabase(t *testing.T, store *Store, filePath string, succeeding int) (int, error) {
	t.Helper()

	tx, beginErr := store.Begin(t.Context())
	require.NoError(t, beginErr)
	queryer := &failingQueryer{q: tx.tx, succeeding: succeeding}
	tx.repo = newRepository(queryer, store.now)

	beleg, err := tx.CreateOrUpdateBeleg(t.Context(), filePath, testBelegData())
	if err == nil {
		err = tx.LinkCategory(t.Context(), testVendorContoso, beleg)
	} else {
		assert.Nil(t, beleg)
	}
	if err == nil {
		err = tx.Commit()
	}
	require.NoError(t, tx.Rollback())

	return queryer.calls, err
}

func TestStore_FindImportedBeleg_databaseFailure(t *testing.T) {
	dataDir := t.TempDir()
	copyDatabaseFixture(t, dataDir)
	store := openStore(t, dataDir)
	filePath := writeFileToImport(t, "invoice content")
	_, importErr := importInTx(t, store, filePath, testBelegData())
	require.NoError(t, importErr)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	beleg, err := store.FindImportedBeleg(ctx, filePath)

	require.ErrorIs(t, err, context.Canceled)
	assert.Nil(t, beleg)
}

// dumpBmDocTables returns all rows of the BmDoc_* tables written by imports.
func dumpBmDocTables(t *testing.T, store *Store) map[string][]map[string]any {
	t.Helper()

	dump := make(map[string][]map[string]any)
	for _, table := range []string{"BmDoc_Asset", "BmDoc_Beleg", "BmDoc_Kategorie", "BmDoc_LinkTable"} {
		dump[table] = dumpTable(t, store, table)
	}

	return dump
}

func dumpTable(t *testing.T, store *Store, table string) []map[string]any {
	t.Helper()

	rows, queryErr := store.db.QueryxContext(t.Context(), "SELECT * FROM "+table+" ORDER BY id")
	require.NoError(t, queryErr)
	defer func() { assert.NoError(t, rows.Close()) }()
	var dump []map[string]any
	for rows.Next() {
		row := make(map[string]any)
		require.NoError(t, rows.MapScan(row))
		dump = append(dump, row)
	}
	require.NoError(t, rows.Err())

	return dump
}

// dataDirFileNames returns the sorted names of the files in dataDir.
func dataDirFileNames(t *testing.T, dataDir string) []string {
	t.Helper()

	entries, readDirErr := os.ReadDir(dataDir)
	require.NoError(t, readDirErr)
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	slices.Sort(names)

	return names
}

func TestStore_Backup_failure(t *testing.T) {
	dataDir := t.TempDir()
	copyDatabaseFixture(t, dataDir)
	store := openStore(t, dataDir)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	backupPath, err := store.Backup(ctx)

	require.ErrorIs(t, err, context.Canceled)
	require.ErrorContains(t, err, "failed to back up BelegManager database")
	assert.Empty(t, backupPath)
	assert.Equal(t, []string{DatabaseFileName}, dataDirFileNames(t, dataDir))
}

func TestStore_PruneBackups_failures(t *testing.T) {
	t.Run("data directory not readable", func(t *testing.T) {
		dataDir := filepath.Join(t.TempDir(), "missing")
		store := &Store{dataDir: dataDir, dbPath: filepath.Join(dataDir, DatabaseFileName)}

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
		store := &Store{root: root, dataDir: dataDir, dbPath: filepath.Join(dataDir, DatabaseFileName)}

		err := store.PruneBackups(t.Context(), 1)

		require.ErrorContains(t, err, "failed to remove old backup")
		assert.Equal(t, backups, dataDirFileNames(t, dataDir))
	})
}

func TestStore_Begin_canceled(t *testing.T) {
	dataDir := t.TempDir()
	copyDatabaseFixture(t, dataDir)
	store := openStore(t, dataDir)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	tx, err := store.Begin(ctx)

	require.ErrorIs(t, err, context.Canceled)
	assert.Nil(t, tx)
}

func TestTx_Commit_afterRollback(t *testing.T) {
	dataDir := t.TempDir()
	copyDatabaseFixture(t, dataDir)
	store := openStore(t, dataDir)
	tx, beginErr := store.Begin(t.Context())
	require.NoError(t, beginErr)
	require.NoError(t, tx.Rollback())

	require.ErrorIs(t, tx.Commit(), sql.ErrTxDone)
	require.NoError(t, tx.Rollback(), "rolling back twice is no error")
}

func TestTx_Rollback_reportsCopiesItCannotRemove(t *testing.T) {
	dataDir := t.TempDir()
	copyDatabaseFixture(t, dataDir)
	store := openStore(t, dataDir)
	tx, beginErr := store.Begin(t.Context())
	require.NoError(t, beginErr)
	_, createErr := tx.CreateOrUpdateBeleg(t.Context(), writeFileToImport(t, "invoice content"), testBelegData())
	require.NoError(t, createErr)
	require.NoError(t, os.Remove(filepath.Join(dataDir, testFileName)))

	err := tx.Rollback()

	require.ErrorIs(t, err, os.ErrNotExist)
	require.ErrorContains(t, err, "failed to remove copied file")
	assert.Empty(t, dumpBmDocTables(t, store)["BmDoc_Beleg"], "the database is rolled back nevertheless")
}

func Test_fileFingerprint_matches_failures(t *testing.T) {
	dataDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dataDir, "file.pdf"), []byte("content"), 0o600))
	root := openRoot(t, dataDir)

	t.Run("existing file not accessible", func(t *testing.T) {
		fingerprint := &fileFingerprint{path: writeFileToImport(t, "content"), size: int64(len("content"))}

		// os.Root refuses a name that escapes the data directory on every OS ("file.pdf/x" is
		// ErrNotExist on Windows).
		sameContent, err := fingerprint.matches(root, "../file.pdf")

		require.ErrorContains(t, err, "failed to check for file ../file.pdf in the data directory")
		assert.False(t, sameContent)
	})

	t.Run("file to import vanished", func(t *testing.T) {
		fingerprint := &fileFingerprint{path: filepath.Join(t.TempDir(), "missing.pdf"), size: int64(len("content"))}

		sameContent, err := fingerprint.matches(root, "file.pdf")

		require.ErrorIs(t, err, os.ErrNotExist)
		require.ErrorContains(t, err, "failed to hash file to import")
		assert.False(t, sameContent)
	})
}
