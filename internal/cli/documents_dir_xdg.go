//go:build !windows

package cli

import (
	"bufio"
	"io"
	"path/filepath"
	"strings"
)

// XDG user directories (https://www.freedesktop.org/wiki/Software/xdg-user-dirs/), not used on Windows.
const (
	xdgDocumentsDirKey  = "XDG_DOCUMENTS_DIR"
	xdgHomePrefix       = "$HOME"
	xdgHomePrefixBraces = "${HOME}"
)

// parseXDGDocumentsDir extracts XDG_DOCUMENTS_DIR from the content of a user-dirs.dirs file
// (see https://www.freedesktop.org/wiki/Software/xdg-user-dirs/), e.g. `XDG_DOCUMENTS_DIR="$HOME/Dokumente"`.
// Values are either relative to $HOME or absolute paths.
func parseXDGDocumentsDir(r io.Reader, homeDir string) (string, bool) {
	documentsDir, found := "", false

	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, hasValue := strings.Cut(line, "=")
		if !hasValue || strings.TrimSpace(key) != xdgDocumentsDirKey {
			continue
		}

		value = strings.Trim(strings.TrimSpace(value), `"`)
		switch {
		case strings.HasPrefix(value, xdgHomePrefixBraces):
			documentsDir = filepath.Join(homeDir, filepath.FromSlash(strings.TrimPrefix(value, xdgHomePrefixBraces)))
		case strings.HasPrefix(value, xdgHomePrefix):
			documentsDir = filepath.Join(homeDir, filepath.FromSlash(strings.TrimPrefix(value, xdgHomePrefix)))
		case filepath.IsAbs(value):
			documentsDir = filepath.Clean(value)
		default:
			continue
		}
		found = true // the last valid assignment wins, as when the file is sourced by a shell
	}

	return documentsDir, found
}
