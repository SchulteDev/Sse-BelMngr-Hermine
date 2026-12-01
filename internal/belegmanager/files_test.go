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
	fileToCopy, createErr := os.CreateTemp(t.TempDir(), "testfile1.txt")
	require.NoError(t, createErr)
	t.Cleanup(func() {
		removeErr := os.Remove(fileToCopy.Name())
		assert.NoError(t, removeErr)
	})

	fileToCopyCloseErr := fileToCopy.Close()
	require.NoError(t, fileToCopyCloseErr)

	targetDirectory := t.TempDir()
	createdFile, createCopyErr := copyFileIntoRoot(t.Context(), fileToCopy.Name(), openRoot(t, targetDirectory), time.Now())
	require.NoError(t, createCopyErr)
	require.NotNil(t, createdFile)

	dirEntries, readDirErr := os.ReadDir(targetDirectory)
	require.NoError(t, readDirErr)
	require.Len(t, dirEntries, 1)
	assert.Equal(t, filepath.Base(fileToCopy.Name()), dirEntries[0].Name())
}

func Test_copyFileIntoRoot_targetAlreadyPresent(t *testing.T) {
	fileToCopy, createErr := os.CreateTemp(t.TempDir(), "testfile2.txt")
	require.NoError(t, createErr)
	fileToCopyName := fileToCopy.Name()
	fileToCopyBaseName := filepath.Base(fileToCopyName)
	t.Cleanup(func() {
		removeErr := os.Remove(fileToCopyName)
		assert.NoError(t, removeErr)
	})

	fileToCopyCloseErr := fileToCopy.Close()
	require.NoError(t, fileToCopyCloseErr)

	targetDirectory := t.TempDir()
	emptyFilePath := filepath.Join(targetDirectory, fileToCopyBaseName)
	emptyFile, createEmptyFileErr := os.Create(emptyFilePath)
	require.NoError(t, createEmptyFileErr)
	require.Equal(t, emptyFilePath, emptyFile.Name())
	t.Cleanup(func() {
		removeErr := os.Remove(emptyFile.Name())
		assert.NoError(t, removeErr)
	})

	emptyFileCloseErr := emptyFile.Close()
	require.NoError(t, emptyFileCloseErr)

	createdFile, createCopyErr := copyFileIntoRoot(t.Context(), fileToCopyName, openRoot(t, targetDirectory), time.Now())
	require.NoError(t, createCopyErr)
	require.NotNil(t, createdFile)

	dirEntries, readDirErr := os.ReadDir(targetDirectory)
	require.NoError(t, readDirErr)
	require.Len(t, dirEntries, 2)
	assert.Equal(t, fileToCopyBaseName, dirEntries[0].Name())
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
