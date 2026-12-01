//go:build unix

package belegmanager

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_copyFileIntoRoot_fixedModeRegardlessOfSource(t *testing.T) {
	previousUmask := syscall.Umask(0o022)
	t.Cleanup(func() { syscall.Umask(previousUmask) })
	for _, sourceMode := range []os.FileMode{0o444, 0o666} {
		t.Run(sourceMode.String(), func(t *testing.T) {
			fileToCopy := filepath.Join(t.TempDir(), "invoice.pdf")
			require.NoError(t, os.WriteFile(fileToCopy, []byte("content"), 0o600))
			require.NoError(t, os.Chmod(fileToCopy, sourceMode))
			targetDirectory := t.TempDir()

			copiedFileName, copyErr := copyFileIntoRoot(t.Context(), fileToCopy, openRoot(t, targetDirectory), time.Now())

			require.NoError(t, copyErr)
			info, statErr := os.Stat(filepath.Join(targetDirectory, copiedFileName))
			require.NoError(t, statErr)
			assert.Equal(t, os.FileMode(copyFileMode), info.Mode().Perm())
		})
	}
}

func Test_copyFileIntoRoot_unreadableSourceLeavesNoCopy(t *testing.T) {
	// A directory can be opened and stat'ed, but reading it fails: the partial copy must be removed.
	sourceDir := filepath.Join(t.TempDir(), "invoice.pdf")
	require.NoError(t, os.Mkdir(sourceDir, 0o700))
	targetDirectory := t.TempDir()

	_, copyErr := copyFileIntoRoot(t.Context(), sourceDir, openRoot(t, targetDirectory), time.Now())

	require.Error(t, copyErr)
	entries, readDirErr := os.ReadDir(targetDirectory)
	require.NoError(t, readDirErr)
	assert.Empty(t, entries)
}
