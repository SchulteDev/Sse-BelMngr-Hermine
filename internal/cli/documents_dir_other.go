//go:build !windows

package cli

import (
	"os"
	"path/filepath"
)

// userDocumentsDir returns the user's documents directory: the XDG documents directory ($XDG_DOCUMENTS_DIR or
// the entry in user-dirs.dirs), else ~/Documents.
func userDocumentsDir() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	fallback := filepath.Join(homeDir, defaultDocumentsDirName)

	if fromEnv := os.Getenv(xdgDocumentsDirKey); fromEnv != "" {
		return fromEnv, nil
	}

	configHome := os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" {
		configHome = filepath.Join(homeDir, ".config")
	}
	userDirsFile, openErr := os.Open(filepath.Join(configHome, "user-dirs.dirs")) //nolint:gosec // the user's own configuration directory
	if openErr != nil {
		return fallback, nil // no readable user-dirs.dirs: the default applies
	}
	defer func() {
		_ = userDirsFile.Close()
	}()

	if documentsDir, found := parseXDGDocumentsDir(userDirsFile, homeDir); found {
		return documentsDir, nil
	}

	return fallback, nil
}
