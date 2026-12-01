//go:build !windows && !darwin

package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_userDocumentsDir_xdg(t *testing.T) {
	homeDir := t.TempDir()
	t.Setenv("HOME", homeDir)
	t.Setenv("XDG_CONFIG_HOME", "")

	t.Setenv(xdgDocumentsDirKey, "")
	documentsDir, err := userDocumentsDir()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(homeDir, "Documents"), documentsDir, "fallback without user-dirs.dirs")

	configDir := filepath.Join(homeDir, ".config")
	require.NoError(t, os.Mkdir(configDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "user-dirs.dirs"), []byte(`XDG_DOCUMENTS_DIR="$HOME/Dokumente"`+"\n"), 0o600))
	documentsDir, err = userDocumentsDir()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(homeDir, "Dokumente"), documentsDir, "from user-dirs.dirs")

	t.Setenv(xdgDocumentsDirKey, "/srv/docs")
	documentsDir, err = userDocumentsDir()
	require.NoError(t, err)
	assert.Equal(t, "/srv/docs", documentsDir, "environment variable wins")
}

func Test_userDocumentsDir_xdgConfigHomeWithoutDocumentsEntry(t *testing.T) {
	homeDir := t.TempDir()
	configHome := t.TempDir()
	t.Setenv("HOME", homeDir)
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv(xdgDocumentsDirKey, "")
	require.NoError(t, os.WriteFile(filepath.Join(configHome, "user-dirs.dirs"), []byte(`XDG_MUSIC_DIR="$HOME/Musik"`+"\n"), 0o600))

	documentsDir, err := userDocumentsDir()

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(homeDir, "Documents"), documentsDir)
}

func Test_userDocumentsDir_withoutHome(t *testing.T) {
	t.Setenv("HOME", "")

	_, err := userDocumentsDir()

	require.Error(t, err)
}

func TestRootCommand_withoutDocumentsDir(t *testing.T) {
	isolateEnvironment(t)
	t.Setenv("HOME", "") // the warning about it goes to stderr

	cmd := newRootCommand(BuildInfo{}, nil)

	assert.Equal(t, "BelegManager-Daten", cmd.Flags().Lookup(flagBelegManagerDataDir).DefValue,
		"without a documents directory the default is relative to the working directory")
}
