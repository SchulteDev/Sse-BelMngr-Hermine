// Package bmtest holds test helpers for a BelegManager data directory; it does not import belegmanager, so that
// belegmanager's own tests can use it.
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

// databaseFileName duplicates belegmanager.DatabaseFileName, which bmtest cannot import.
const databaseFileName = "BelegManager.db4"

// CopyEmptyDatabase copies the empty fixture database (schema 22003).
func CopyEmptyDatabase(t *testing.T, dataDir string) string {
	t.Helper()

	_, thisFile, _, ok := runtime.Caller(0)
	require.True(t, ok)
	content, readErr := os.ReadFile(filepath.Join(filepath.Dir(thisFile), "..", "testdata", "BelegManager_empty.db4"))
	require.NoError(t, readErr)

	return WriteFile(t, dataDir, databaseFileName, string(content))
}

// OpenDB creates the database file if it is missing.
func OpenDB(t *testing.T, dataDir string) *sqlx.DB {
	t.Helper()

	db, openErr := sqlx.Open("sqlite", "file:"+filepath.Join(dataDir, databaseFileName))
	require.NoError(t, openErr)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	return db
}

// DumpBmDocTables dumps the tables an import writes.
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

func WriteFile(t *testing.T, dir, name, content string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600)) //nolint:gosec // G703: tests write into their own temporary directories

	return path
}
