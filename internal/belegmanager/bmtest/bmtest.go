// Package bmtest holds test helpers for a BelegManager data directory: copies of the empty fixture
// database, a second connection to inspect it, and listings of its tables and files. It is used only by
// tests; it does not import belegmanager, so that belegmanager's own tests can use it too.
package bmtest

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite" // database driver
)

// databaseFileName is belegmanager.DatabaseFileName.
const databaseFileName = "BelegManager.db4"

// CopyEmptyDatabase copies the empty BelegManager database (schema 22003) into dataDir and returns the copy's path.
func CopyEmptyDatabase(t *testing.T, dataDir string) string {
	t.Helper()

	_, thisFile, _, ok := runtime.Caller(0)
	require.True(t, ok)
	content, readErr := os.ReadFile(filepath.Join(filepath.Dir(thisFile), "..", "testdata", "BelegManager_empty.db4"))
	require.NoError(t, readErr)

	return WriteFile(t, dataDir, databaseFileName, string(content))
}

// OpenDB opens a connection to the database in dataDir, creating the file if missing, and closes it at the end of
// the test.
func OpenDB(t *testing.T, dataDir string) *sqlx.DB {
	t.Helper()

	db, openErr := sqlx.Open("sqlite", "file:"+filepath.Join(dataDir, databaseFileName))
	require.NoError(t, openErr)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	return db
}

// DumpBmDocTables returns all rows of the tables an import writes, by table, ordered by id.
func DumpBmDocTables(t *testing.T, db *sqlx.DB) map[string][]map[string]any {
	t.Helper()

	dump := make(map[string][]map[string]any)
	for _, table := range []string{"BmDoc_Asset", "BmDoc_Beleg", "BmDoc_Kategorie", "BmDoc_LinkTable"} {
		dump[table] = dumpTable(t, db, table)
	}

	return dump
}

func dumpTable(t *testing.T, db *sqlx.DB, table string) []map[string]any {
	t.Helper()

	rows, queryErr := db.QueryxContext(t.Context(), "SELECT * FROM "+table+" ORDER BY id") //nolint:sqlclosecheck // closed by the deferred func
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

// DataDirFiles returns the names of the files in dir, sorted.
func DataDirFiles(t *testing.T, dir string) []string {
	t.Helper()

	entries, readErr := os.ReadDir(dir)
	require.NoError(t, readErr)
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	return names
}

// WriteFile writes content to the file name in dir and returns its path.
func WriteFile(t *testing.T, dir, name, content string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600)) //nolint:gosec // G703: tests write into their own temporary directories

	return path
}
