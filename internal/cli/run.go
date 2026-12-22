package cli

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/docintel"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/importer"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

func runImport(ctx context.Context, out io.Writer, cfg Config) error {
	logger := newLogger(out, cfg.LogLevel)
	ctx = logctx.With(ctx, logger)

	filesToImport, globErr := doublestar.FilepathGlob(cfg.FilesToImportGlob, doublestar.WithFilesOnly())
	if globErr != nil {
		return fmt.Errorf("failed to get files to import from glob pattern %q: %w", cfg.FilesToImportGlob, globErr)
	}
	logger.DebugContext(ctx, "Found files to import", slog.String("glob_pattern", cfg.FilesToImportGlob), slog.Int("count", len(filesToImport)))
	if len(filesToImport) == 0 {
		logger.InfoContext(ctx, "No files to import found")
		return nil
	}

	store, openErr := belegmanager.Open(ctx, cfg.BelegManagerDataDir)
	if openErr != nil {
		return openErr
	}
	defer func() {
		if closeErr := store.Close(); closeErr != nil {
			logger.WarnContext(ctx, "Failed to close BelegManager database", slog.Any("error", closeErr))
		}
	}()

	analyzer := docintel.New(docintel.Config{Endpoint: cfg.DIEndpoint, Key: cfg.DIKey, Timeout: cfg.DITimeout})
	options := importer.Options{Concurrency: cfg.Concurrency, KeepBackups: cfg.KeepBackups}

	return importer.New(analyzer, store, options).Run(ctx, filesToImport)
}
