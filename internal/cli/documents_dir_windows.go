//go:build windows

package cli

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// userDocumentsDir returns the Documents known folder, which honors a redirection, e.g. to OneDrive.
func userDocumentsDir() (string, error) {
	if documentsDir, err := windows.KnownFolderPath(windows.FOLDERID_Documents, 0); err == nil && documentsDir != "" {
		return documentsDir, nil
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(homeDir, defaultDocumentsDirName), nil
}
