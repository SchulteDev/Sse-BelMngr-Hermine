// Package importer performs a whole run: it backs up the BelegManager database, analyzes the invoice files with
// Document Intelligence, imports the results into BelegManager and writes the import log. Files already imported
// unchanged are skipped, the others are analyzed concurrently, and every analyzed document is imported in its own
// transaction by a single writer.
package importer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/docintel"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

// ErrImportFailures means the run completed, but documents failed to import.
var ErrImportFailures = errors.New("import incomplete")

var (
	errNotAnInvoice = errors.New("document is not an invoice")
	errNoDocument   = errors.New("no document recognized")
	// errMultipleInvoices exists because a file is stored as one BelegManager asset, which belongs to one Beleg.
	errMultipleInvoices = errors.New("file contains more than one invoice, only the first one is imported")
)

type Analyzer interface {
	Analyze(ctx context.Context, filePath string) (*docintel.AnalyzeResult, error)
}

// importResult is the outcome for one document of a file, or for the file if it could not be analyzed.
type importResult struct {
	file     string
	document *docintel.Document
	// beleg is the existing one if skipped.
	beleg   *belegmanager.Beleg
	skipped bool
	err     error
}

type Options struct {
	Concurrency int
	// KeepBackups is the number of database backups to keep; 0 keeps all.
	KeepBackups int
}

type Importer struct {
	analyzer Analyzer
	store    *belegmanager.Store
	options  Options
}

func New(analyzer Analyzer, store *belegmanager.Store, options Options) *Importer {
	return &Importer{analyzer: analyzer, store: store, options: options}
}

// Run carries on after a file fails and reports the failures only at the end, as ErrImportFailures; skipped files are
// no failures.
func (im *Importer) Run(ctx context.Context, files []string) error {
	logger := logctx.From(ctx)
	runAt := time.Now()

	// Nothing may be written before the backup.
	backupPath, backupErr := im.store.Backup(ctx, runAt)
	if backupErr != nil {
		return backupErr
	}
	logger.InfoContext(ctx, "Backed up BelegManager database", slog.String("backup_file", backupPath))
	if pruneErr := im.store.PruneBackups(ctx, im.options.KeepBackups); pruneErr != nil {
		logger.WarnContext(ctx, "Failed to remove old BelegManager database backups", slog.Any("error", pruneErr))
	}

	results := im.importFiles(ctx, files)

	// The log is written after an interruption too: it tells what was imported until then.
	logFilePath, logErr := writeLogFile(im.store.DataDir(), runAt, results)
	if logErr != nil {
		logger.WarnContext(ctx, "Failed to write CSV import log", slog.Any("error", logErr))
	} else {
		logger.InfoContext(ctx, "Wrote CSV import log", slog.String("csv_log_file", logFilePath))
	}

	if ctx.Err() != nil {
		return fmt.Errorf("import interrupted: %w", context.Cause(ctx))
	}

	return importFailuresErr(results)
}

func importFailuresErr(results []importResult) error {
	failed := 0
	for _, result := range results {
		if result.status() == statusFailed {
			failed++
		}
	}
	if failed == 0 {
		return nil
	}

	return fmt.Errorf("%w: %d of %d documents failed, see the warnings above and the CSV import log",
		ErrImportFailures, failed, len(results))
}

// importFiles returns the results in the order of files.
func (im *Importer) importFiles(ctx context.Context, files []string) []importResult {
	resultsPerFile := make([][]importResult, len(files))

	var g errgroup.Group
	g.SetLimit(max(im.options.Concurrency, 1))
	for i, file := range files {
		g.Go(func() error {
			resultsPerFile[i] = im.processFile(ctx, file)
			return nil
		})
	}
	_ = g.Wait() // processFile reports failures per file in its results, never as error

	var results []importResult
	for _, r := range resultsPerFile {
		results = append(results, r...)
	}

	return results
}

// processFile is the boundary where per-file failures are logged.
func (im *Importer) processFile(ctx context.Context, rawFilePath string) []importResult {
	filePath := filepath.Clean(rawFilePath)
	fileLogger := logctx.From(ctx).With(slog.String("file", filePath))
	ctx = logctx.With(ctx, fileLogger)
	fileLogger.DebugContext(ctx, "Processing file")

	importedBeleg, findErr := im.store.FindImported(ctx, filePath)
	if findErr != nil {
		fileLogger.WarnContext(ctx, "Failed to check whether the file is already imported", slog.Any("error", findErr))
		return []importResult{{file: filePath, err: findErr}}
	}
	if importedBeleg != nil {
		fileLogger.InfoContext(ctx, "File already imported, skipped",
			slog.Any("beleg_id", importedBeleg.ID), slog.String("beleg_name", importedBeleg.Name))
		return []importResult{{file: filePath, beleg: importedBeleg, skipped: true}}
	}

	analysisResult, analyzeErr := im.analyzer.Analyze(ctx, filePath)
	if analyzeErr != nil {
		fileLogger.WarnContext(ctx, "Failed to analyze file", slog.Any("error", analyzeErr))
		return []importResult{{file: filePath, err: analyzeErr}}
	}

	if len(analysisResult.Documents) == 0 {
		fileLogger.WarnContext(ctx, "Failed to import file", slog.Any("error", errNoDocument))
		return []importResult{{file: filePath, err: errNoDocument}}
	}

	results := make([]importResult, 0, len(analysisResult.Documents))
	invoiceAttempted := false
	for i, document := range analysisResult.Documents {
		result := importResult{file: filePath, document: &document}
		docLogger := fileLogger.With(slog.Int("document", i+1))
		docLogger.DebugContext(ctx, "File analyzed, importing document")

		switch {
		case !document.IsInvoice():
			result.err = fmt.Errorf("%w, but %q", errNotAnInvoice, document.DocType)
		case invoiceAttempted:
			result.err = errMultipleInvoices
		default:
			invoiceAttempted = true
			result.beleg, result.err = im.store.Import(logctx.With(ctx, docLogger), filePath, belegData(&document))
		}
		if result.err != nil {
			docLogger.WarnContext(ctx, "Failed to import document", slog.Any("error", result.err))
		} else {
			docLogger.DebugContext(ctx, "Document imported")
		}

		results = append(results, result)
	}

	return results
}
