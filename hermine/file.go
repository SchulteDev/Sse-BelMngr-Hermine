package hermine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

// copyFileIntoDirectoryIfTargetDoesNotExist copies filePath into directoryPath and returns the name of the copy.
// If a file with the same name already exists there, a timestamp is appended to the name of the copy.
func copyFileIntoDirectoryIfTargetDoesNotExist(ctx context.Context, filePath, directoryPath string) (string, error) {
	logger := logctx.From(ctx)
	fileName := filepath.Base(filePath)
	targetFilePath := filepath.Join(directoryPath, fileName)
	copyErr := copyFileToTargetIfTargetDoesNotExist(filePath, targetFilePath)
	if errors.Is(copyErr, os.ErrExist) {
		fileExt := filepath.Ext(fileName)
		fileNameWithTimeSuffix := fmt.Sprintf("%s_%s%s", fileName[:len(fileName)-len(fileExt)], now().Format(flatDateTime), fileExt)
		logger.DebugContext(ctx, "File already exists, copying with time suffix",
			slog.String("existing", targetFilePath), slog.String("target", fileNameWithTimeSuffix))
		fileName = fileNameWithTimeSuffix
		targetFilePath = filepath.Join(directoryPath, fileName)
		copyErr = copyFileToTargetIfTargetDoesNotExist(filePath, targetFilePath)
	}
	if copyErr != nil {
		return "", fmt.Errorf("failed to copy %s into %s: %w", filePath, directoryPath, copyErr)
	}

	logger.DebugContext(ctx, "Copied file", slog.String("source", filePath), slog.String("target", targetFilePath))
	return fileName, nil
}

// copyFileToTargetIfTargetDoesNotExist copies filePath to targetPath with the same permissions. It returns an
// error matching os.ErrExist if targetPath already exists.
func copyFileToTargetIfTargetDoesNotExist(filePath, targetPath string) (err error) {
	sourceFile, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, sourceFile.Close()) }()

	sourceInfo, err := sourceFile.Stat()
	if err != nil {
		return err
	}

	if _, targetStatErr := os.Stat(targetPath); targetStatErr == nil {
		return fmt.Errorf("target file %s: %w", targetPath, os.ErrExist)
	} else if !errors.Is(targetStatErr, os.ErrNotExist) {
		return targetStatErr
	}

	destinationFile, err := os.Create(targetPath)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, destinationFile.Close()) }()

	if _, err := io.Copy(destinationFile, sourceFile); err != nil {
		return err
	}
	if err := os.Chmod(targetPath, sourceInfo.Mode()); err != nil {
		return err
	}

	return destinationFile.Sync()
}
