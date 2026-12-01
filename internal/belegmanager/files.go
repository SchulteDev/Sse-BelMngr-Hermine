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

const (
	maxCopyNames = 100
	// copyFileMode ignores the source's mode: a read-only source (Windows attribute) must not make the copy undeletable.
	copyFileMode = 0o600
)

// copyFileIntoRoot never overwrites: a taken name becomes invoice_<now>.pdf, then invoice_<now>_2.pdf, ...
func copyFileIntoRoot(ctx context.Context, filePath string, root *os.Root, now time.Time) (string, error) {
	source, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to copy %s into %s: %w", filePath, root.Name(), err)
	}

	return copyIntoRoot(ctx, source, filePath, root, now)
}

// copyIntoRoot closes source and leaves no copy behind on any error, a failing Close of source included.
func copyIntoRoot(ctx context.Context, source io.ReadCloser, filePath string, root *os.Root, now time.Time) (string, error) {
	fileName, copyErr := writeUnderFreeName(ctx, source, filepath.Base(filePath), root, now)
	closeErr := source.Close()
	if copyErr == nil && closeErr != nil {
		copyErr = errors.Join(closeErr, root.Remove(fileName))
	} else {
		copyErr = errors.Join(copyErr, closeErr)
	}
	if copyErr != nil {
		return "", fmt.Errorf("failed to copy %s into %s: %w", filePath, root.Name(), copyErr)
	}

	logctx.From(ctx).DebugContext(ctx, "Copied file", slog.String("source", filePath), slog.String("target", filepath.Join(root.Name(), fileName)))
	return fileName, nil
}

func writeUnderFreeName(ctx context.Context, r io.Reader, baseName string, root *os.Root, now time.Time) (string, error) {
	for attempt := range maxCopyNames {
		fileName := copyName(baseName, now, attempt)
		writeErr := writeNewFile(root, fileName, r)
		if !errors.Is(writeErr, os.ErrExist) {
			return fileName, writeErr
		}
		logctx.From(ctx).DebugContext(ctx, "File name taken, trying another one", slog.String("existing", fileName))
	}

	return "", fmt.Errorf("%d names tried, all taken: %w", maxCopyNames, os.ErrExist)
}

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

// writeNewFile returns os.ErrExist without reading r, so that the caller can retry r under another name.
func writeNewFile(root *os.Root, name string, r io.Reader) error {
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, copyFileMode)
	if err != nil {
		return err
	}

	_, err = io.Copy(file, r)
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return errors.Join(err, root.Remove(name))
	}

	return nil
}
