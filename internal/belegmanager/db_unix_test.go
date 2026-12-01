//go:build unix

package belegmanager

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func Test_sqliteDSN_workingDirectoryRemoved(t *testing.T) {
	workDir := t.TempDir()
	t.Chdir(workDir)
	require.NoError(t, os.Remove(workDir))

	_, err := sqliteDSN(DatabaseFileName)

	require.Error(t, err, "a relative path cannot be made absolute without a working directory")
}
