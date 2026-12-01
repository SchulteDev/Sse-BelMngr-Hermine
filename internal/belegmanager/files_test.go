package belegmanager

import (
	"os"
	"path/filepath"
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
