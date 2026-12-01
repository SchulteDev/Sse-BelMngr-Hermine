package belegmanager

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

// maxCopyNames bounds the names copyFileIntoRoot tries for one file.
const maxCopyNames = 100

// copyFileIntoRoot copies filePath into the directory root and returns the name of the copy. If a file with
// the same name already exists there, the timestamp now is appended to the name of the copy, and if that is
// taken too, a counter: invoice.pdf, invoice_<now>.pdf, invoice_<now>_2.pdf, invoice_<now>_3.pdf, ...
func copyFileIntoRoot(ctx context.Context, filePath string, root *os.Root, now time.Time) (string, error) {
	logger := logctx.From(ctx)
	baseName := filepath.Base(filePath)
	for attempt := range maxCopyNames {
		fileName := copyName(baseName, now, attempt)
		copyErr := copyFileToRoot(filePath, root, fileName)
		if copyErr == nil {
			logger.DebugContext(ctx, "Copied file", slog.String("source", filePath), slog.String("target", filepath.Join(root.Name(), fileName)))
			return fileName, nil
		}
		if !errors.Is(copyErr, os.ErrExist) {
			return "", fmt.Errorf("failed to copy %s into %s: %w", filePath, root.Name(), copyErr)
		}
		logger.DebugContext(ctx, "File name taken, trying another one", slog.String("existing", fileName))
	}

	return "", fmt.Errorf("failed to copy %s into %s: %d names tried, all taken: %w", filePath, root.Name(), maxCopyNames, os.ErrExist)
}

// copyName returns the name of the copy of a file named baseName for the 0-based attempt.
func copyName(baseName string, now time.Time, attempt int) string {
	if attempt == 0 {
		return baseName
	}
	ext := filepath.Ext(baseName)
	suffix := "_" + now.Format(flatDateTime)
	if attempt > 1 {
		suffix += "_" + strconv.Itoa(attempt)
	}

	return baseName[:len(baseName)-len(ext)] + suffix + ext
}

// copyFileToRoot copies filePath to name within root with the same permissions. It returns an error matching
// os.ErrExist if name already exists; a partially written copy is removed again.
func copyFileToRoot(filePath string, root *os.Root, name string) (err error) {
	sourceFile, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, sourceFile.Close()) }()

	sourceInfo, err := sourceFile.Stat()
	if err != nil {
		return err
	}

	destinationFile, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, sourceInfo.Mode().Perm())
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, destinationFile.Close())
		if err != nil {
			err = errors.Join(err, root.Remove(name))
		}
	}()

	if _, err := io.Copy(destinationFile, sourceFile); err != nil {
		return err
	}

	// Chmod applies the permissions without the umask that OpenFile is subject to.
	return errors.Join(destinationFile.Chmod(sourceInfo.Mode()), destinationFile.Sync())
}
