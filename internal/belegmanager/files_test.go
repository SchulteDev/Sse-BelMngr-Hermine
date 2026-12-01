package belegmanager

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_copyFileIntoRoot_copyOneFile(t *testing.T) {
	fileToCopy := filepath.Join(t.TempDir(), "testfile1.txt")
	require.NoError(t, os.WriteFile(fileToCopy, []byte("content"), 0o640))
	targetDirectory := t.TempDir()

	copiedFileName, copyErr := copyFileIntoRoot(t.Context(), fileToCopy, openRoot(t, targetDirectory), time.Now())

	require.NoError(t, copyErr)
	assert.Equal(t, "testfile1.txt", copiedFileName)
	dirEntries, readDirErr := os.ReadDir(targetDirectory)
	require.NoError(t, readDirErr)
	require.Len(t, dirEntries, 1)
	copiedContent, readErr := os.ReadFile(filepath.Join(targetDirectory, copiedFileName))
	require.NoError(t, readErr)
	assert.Equal(t, "content", string(copiedContent))
}

func Test_copyFileIntoRoot_targetAlreadyPresent(t *testing.T) {
	fileToCopy := filepath.Join(t.TempDir(), "testfile2.txt")
	require.NoError(t, os.WriteFile(fileToCopy, []byte("new content"), 0o600))
	targetDirectory := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(targetDirectory, "testfile2.txt"), nil, 0o600))

	copiedFileName, copyErr := copyFileIntoRoot(t.Context(), fileToCopy, openRoot(t, targetDirectory),
		time.Date(2026, 12, 1, 9, 30, 15, 0, time.UTC))

	require.NoError(t, copyErr)
	assert.Equal(t, "testfile2_20261201093015.txt", copiedFileName)
	existingContent, readErr := os.ReadFile(filepath.Join(targetDirectory, "testfile2.txt"))
	require.NoError(t, readErr)
	assert.Empty(t, existingContent, "the existing file must not be overwritten")
	copiedContent, readErr := os.ReadFile(filepath.Join(targetDirectory, copiedFileName))
	require.NoError(t, readErr)
	assert.Equal(t, "new content", string(copiedContent))
}

func Test_copyFileIntoRoot_sameNameThreeTimesInOneSecond(t *testing.T) {
	targetDirectory := t.TempDir()
	root := openRoot(t, targetDirectory)
	now := time.Date(2026, 12, 1, 9, 30, 15, 0, time.UTC)
	wantNames := []string{"invoice.pdf", "invoice_20261201093015.pdf", "invoice_20261201093015_2.pdf", "invoice_20261201093015_3.pdf"}

	for i, wantName := range wantNames {
		content := fmt.Sprintf("content %d", i)
		fileToCopy := filepath.Join(t.TempDir(), "invoice.pdf")
		require.NoError(t, os.WriteFile(fileToCopy, []byte(content), 0o600))

		copiedFileName, copyErr := copyFileIntoRoot(t.Context(), fileToCopy, root, now)

		require.NoError(t, copyErr)
		assert.Equal(t, wantName, copiedFileName)
		copiedContent, readErr := os.ReadFile(filepath.Join(targetDirectory, copiedFileName))
		require.NoError(t, readErr)
		assert.Equal(t, content, string(copiedContent))
	}
}

func Test_copyFileIntoRoot_allNamesTaken(t *testing.T) {
	targetDirectory := t.TempDir()
	now := time.Date(2026, 12, 1, 9, 30, 15, 0, time.UTC)
	for attempt := range maxCopyNames {
		require.NoError(t, os.WriteFile(filepath.Join(targetDirectory, copyName("a.pdf", now, attempt)), nil, 0o600))
	}
	fileToCopy := filepath.Join(t.TempDir(), "a.pdf")
	require.NoError(t, os.WriteFile(fileToCopy, []byte("content"), 0o600))

	_, err := copyFileIntoRoot(t.Context(), fileToCopy, openRoot(t, targetDirectory), now)

	require.ErrorIs(t, err, os.ErrExist)
	require.ErrorContains(t, err, "100 names tried")
	entries, readDirErr := os.ReadDir(targetDirectory)
	require.NoError(t, readDirErr)
	assert.Len(t, entries, maxCopyNames)
}

func Test_copyName(t *testing.T) {
	now := time.Date(2026, 12, 1, 9, 30, 15, 0, time.UTC)

	assert.Equal(t, "scan", copyName("scan", now, 0))
	assert.Equal(t, "scan_20261201093015", copyName("scan", now, 1))
	assert.Equal(t, "a.b_20261201093015_2.pdf", copyName("a.b.pdf", now, 2))
}

func Test_copyFileIntoRoot_missingSource(t *testing.T) {
	targetDirectory := t.TempDir()

	_, err := copyFileIntoRoot(t.Context(), filepath.Join(t.TempDir(), "missing.pdf"), openRoot(t, targetDirectory), time.Now())

	require.ErrorIs(t, err, os.ErrNotExist)
	dirEntries, readDirErr := os.ReadDir(targetDirectory)
	require.NoError(t, readDirErr)
	assert.Empty(t, dirEntries)
}

func openRoot(t *testing.T, dir string) *os.Root {
	t.Helper()

	root, err := os.OpenRoot(dir)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, root.Close()) })

	return root
}

// failingCloser reads like its Reader, but fails to close.
type failingCloser struct{ io.Reader }

func (failingCloser) Close() error { return errInjected }

func Test_copyIntoRoot_sourceCloseFailsLeavesNoCopy(t *testing.T) {
	targetDirectory := t.TempDir()

	_, err := copyIntoRoot(t.Context(), failingCloser{strings.NewReader("content")}, "invoice.pdf", openRoot(t, targetDirectory), time.Now())

	require.ErrorIs(t, err, errInjected)
	entries, readDirErr := os.ReadDir(targetDirectory)
	require.NoError(t, readDirErr)
	assert.Empty(t, entries)
}
