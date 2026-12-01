//go:build !windows

package cli

import (
	"os"
	"path/filepath"
	"runtime"
)

// userDocumentsDir returns the user's documents directory: on Linux/BSD the XDG documents directory
// ($XDG_DOCUMENTS_DIR or the entry in user-dirs.dirs), otherwise or as fallback ~/Documents.
func userDocumentsDir() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	fallback := filepath.Join(homeDir, defaultDocumentsDirName)
	if runtime.GOOS == "darwin" {
		return fallback, nil
	}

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
