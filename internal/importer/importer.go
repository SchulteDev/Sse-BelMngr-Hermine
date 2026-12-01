// Package importer analyzes invoice files with Document Intelligence and imports the results into BelegManager:
// files already imported unchanged are skipped, the others are analyzed concurrently, and every analyzed document
// is imported in its own transaction by a single writer.
package importer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"

	"golang.org/x/sync/errgroup"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/docintel"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

var (
	ErrNotAnInvoice = errors.New("document is not an invoice")
	ErrNoDocument   = errors.New("no document recognized")
	// ErrMultipleInvoices exists because a file is stored as one BelegManager asset, which belongs to one Beleg.
	ErrMultipleInvoices = errors.New("file contains more than one invoice, only the first one is imported")
)

type Analyzer interface {
	Analyze(ctx context.Context, filePath string) (*docintel.AnalyzeResult, error)
}

// Result is the outcome for one document of a file, or for the file if it could not be analyzed.
type Result struct {
	File     string
	Document *docintel.Document
	// Beleg is the existing one if Skipped.
	Beleg   *belegmanager.Beleg
	Skipped bool
	Err     error
}

type Importer struct {
	analyzer    Analyzer
	store       *belegmanager.Store
	concurrency int
	// dbSem serializes the database access (lookups and transactions): SQLite has a single writer.
	dbSem chan struct{}
}

func New(analyzer Analyzer, store *belegmanager.Store, concurrency int) *Importer {
	return &Importer{analyzer: analyzer, store: store, concurrency: max(concurrency, 1), dbSem: make(chan struct{}, 1)}
}

// Run returns the results in the order of files.
func (im *Importer) Run(ctx context.Context, files []string) []Result {
	resultsPerFile := make([][]Result, len(files))

	var g errgroup.Group
	g.SetLimit(im.concurrency)
	for i, file := range files {
		g.Go(func() error {
			resultsPerFile[i] = im.processFile(ctx, file)
			return nil
		})
	}
	_ = g.Wait() // processFile reports failures per file in its results, never as error

	var results []Result
	for _, r := range resultsPerFile {
		results = append(results, r...)
	}

	return results
}

// processFile is the boundary where per-file failures are logged.
func (im *Importer) processFile(ctx context.Context, rawFilePath string) []Result {
	filePath := filepath.Clean(rawFilePath)
	fileLogger := logctx.From(ctx).With(slog.String("file", filePath))
	ctx = logctx.With(ctx, fileLogger)
	fileLogger.DebugContext(ctx, "Processing file")

	importedBeleg, unassigned, findErr := im.findImported(ctx, filePath)
	if findErr != nil {
		fileLogger.WarnContext(ctx, "Failed to check whether the file is already imported", slog.Any("error", findErr))
		return []Result{{File: filePath, Err: findErr}}
	}
	if importedBeleg != nil {
		fileLogger.InfoContext(ctx, "File already imported, skipped",
			slog.Any("beleg_id", importedBeleg.ID), slog.String("beleg_name", importedBeleg.Name))
		return []Result{{File: filePath, Beleg: importedBeleg, Skipped: true}}
	}

	analysisResult, analyzeErr := im.analyzer.Analyze(ctx, filePath)
	if analyzeErr != nil {
		fileLogger.WarnContext(ctx, "Failed to analyze file", slog.Any("error", analyzeErr))
		return []Result{{File: filePath, Err: analyzeErr}}
	}

	if len(analysisResult.Documents) == 0 {
		fileLogger.WarnContext(ctx, "Failed to import file", slog.Any("error", ErrNoDocument))
		return []Result{{File: filePath, Err: ErrNoDocument}}
	}

	results := make([]Result, 0, len(analysisResult.Documents))
	invoiceAttempted := false
	for i, document := range analysisResult.Documents {
		result := Result{File: filePath, Document: &document}
		docLogger := fileLogger.With(slog.Int("document", i+1))
		docLogger.DebugContext(ctx, "File analyzed, importing document")

		if invoiceAttempted && document.IsInvoice() {
			result.Err = ErrMultipleInvoices
		} else {
			result.Beleg, result.Err = im.importDocument(logctx.With(ctx, docLogger), filePath, &document, unassigned)
		}
		invoiceAttempted = invoiceAttempted || document.IsInvoice()
		if result.Err != nil {
			docLogger.WarnContext(ctx, "Failed to import document", slog.Any("error", result.Err))
		} else {
			docLogger.DebugContext(ctx, "Document imported")
		}

		results = append(results, result)
	}

	return results
}

func (im *Importer) findImported(ctx context.Context, filePath string) (*belegmanager.Beleg, *belegmanager.Asset, error) {
	if err := im.acquireDatabase(ctx); err != nil {
		return nil, nil, err
	}
	defer im.releaseDatabase()

	return im.store.FindImported(ctx, filePath)
}

func (im *Importer) acquireDatabase(ctx context.Context) error {
	select {
	case im.dbSem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("waiting for the database: %w", context.Cause(ctx))
	}
}

func (im *Importer) releaseDatabase() {
	<-im.dbSem
}

func (im *Importer) importDocument(ctx context.Context, filePath string, document *docintel.Document, unassigned *belegmanager.Asset) (_ *belegmanager.Beleg, err error) {
	if !document.IsInvoice() {
		return nil, fmt.Errorf("%w, but %q", ErrNotAnInvoice, document.DocType)
	}

	if err := im.acquireDatabase(ctx); err != nil {
		return nil, err
	}
	defer im.releaseDatabase()

	tx, err := im.store.Begin(ctx)
	if err != nil {
		return nil, err
	}
	// Rollback is a no-op after a successful Commit.
	defer func() { err = errors.Join(err, tx.Rollback()) }()

	beleg, err := importInTx(ctx, tx, filePath, document, unassigned)
	if err != nil {
		return nil, err
	}
	logctx.From(ctx).DebugContext(ctx, "Transaction committed")

	return beleg, nil
}

func importInTx(ctx context.Context, tx *belegmanager.Tx, filePath string, document *docintel.Document, unassigned *belegmanager.Asset) (*belegmanager.Beleg, error) {
	beleg, err := tx.CreateBeleg(ctx, filePath, belegData(document), unassigned)
	if err != nil {
		return nil, err
	}
	categories := []struct{ label, field string }{
		{"customer", docintel.FieldCustomerName},
		{"vendor", docintel.FieldVendorName},
	}
	for _, category := range categories {
		categoryName := document.ContentCommaSeparated(category.field)
		if categoryName == "" {
			continue
		}
		if err := tx.LinkCategory(ctx, categoryName, beleg); err != nil {
			return nil, fmt.Errorf("failed to link %s category: %w", category.label, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return beleg, nil
}
