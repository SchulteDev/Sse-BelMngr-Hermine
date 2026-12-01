package belegmanager

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

// copyFileIntoRoot copies filePath into the directory root and returns the name of the copy. If a file with
// the same name already exists there, the timestamp now is appended to the name of the copy.
func copyFileIntoRoot(ctx context.Context, filePath string, root *os.Root, now time.Time) (string, error) {
	logger := logctx.From(ctx)
	fileName := filepath.Base(filePath)
	copyErr := copyFileToRoot(filePath, root, fileName)
	if errors.Is(copyErr, os.ErrExist) {
		fileExt := filepath.Ext(fileName)
		fileNameWithTimeSuffix := fmt.Sprintf("%s_%s%s", fileName[:len(fileName)-len(fileExt)], now.Format(flatDateTime), fileExt)
		logger.DebugContext(ctx, "File already exists, copying with time suffix",
			slog.String("existing", fileName), slog.String("target", fileNameWithTimeSuffix))
		fileName = fileNameWithTimeSuffix
		copyErr = copyFileToRoot(filePath, root, fileName)
	}
	if copyErr != nil {
		return "", fmt.Errorf("failed to copy %s into %s: %w", filePath, root.Name(), copyErr)
	}

	logger.DebugContext(ctx, "Copied file", slog.String("source", filePath), slog.String("target", filepath.Join(root.Name(), fileName)))
	return fileName, nil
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
