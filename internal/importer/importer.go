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
	// ErrNotAnInvoice is returned for analyzed documents that Document Intelligence did not classify as invoice.
	ErrNotAnInvoice = errors.New("document is not an invoice")
	// ErrNoDocument is returned for files in which Document Intelligence recognized no document.
	ErrNoDocument = errors.New("no document recognized")
	// ErrMultipleInvoices is returned for every invoice of a file after the first one: a file is stored as one
	// BelegManager asset, which belongs to one Beleg.
	ErrMultipleInvoices = errors.New("file contains more than one invoice, only the first one is imported")
)

// Analyzer analyzes a document file, e.g. *docintel.Client.
type Analyzer interface {
	Analyze(ctx context.Context, filePath string) (*docintel.AnalyzeResult, error)
}

// Store begins transactions on the BelegManager database, see BelegManagerStore.
type Store interface {
	// FindImportedBeleg returns the Beleg of the file at filePath if it is already imported unchanged, else nil.
	FindImportedBeleg(ctx context.Context, filePath string) (*belegmanager.Beleg, error)
	Begin(ctx context.Context) (Tx, error)
}

// Tx is a transaction importing one document, see *belegmanager.Tx.
type Tx interface {
	CreateOrUpdateBeleg(ctx context.Context, filePath string, data belegmanager.BelegData) (*belegmanager.Beleg, error)
	LinkCategory(ctx context.Context, categoryName string, beleg *belegmanager.Beleg) error
	Commit() error
	Rollback() error
}

// BelegManagerStore adapts *belegmanager.Store to Store.
type BelegManagerStore struct {
	// Store is the opened BelegManager store.
	Store *belegmanager.Store
}

// FindImportedBeleg returns the Beleg of the file at filePath if it is already imported unchanged, see
// (*belegmanager.Store).FindImportedBeleg.
func (s BelegManagerStore) FindImportedBeleg(ctx context.Context, filePath string) (*belegmanager.Beleg, error) {
	return s.Store.FindImportedBeleg(ctx, filePath)
}

// Begin begins a transaction on the BelegManager database.
func (s BelegManagerStore) Begin(ctx context.Context) (Tx, error) { //nolint:ireturn // implements the Store seam
	tx, err := s.Store.Begin(ctx)
	if err != nil {
		return nil, err
	}

	return tx, nil
}

// Result is the outcome for one document of a file, or for the file if it could not be analyzed.
type Result struct {
	// File is the path of the imported file.
	File string
	// Document is the analyzed document, nil if the analysis failed.
	Document *docintel.Document
	// Beleg is the created or updated Beleg (the existing one if Skipped), nil if the import failed.
	Beleg *belegmanager.Beleg
	// Skipped reports that the file was already imported unchanged and was not analyzed again.
	Skipped bool
	// Err is the reason the analysis or the import failed.
	Err error
}

// Importer analyzes files and imports them into BelegManager.
type Importer struct {
	analyzer    Analyzer
	store       Store
	concurrency int
	// writeSem serializes the database access (lookups and transactions): SQLite has a single writer.
	writeSem chan struct{}
}

// New returns an Importer analyzing at most concurrency files at a time.
func New(analyzer Analyzer, store Store, concurrency int) *Importer {
	return &Importer{analyzer: analyzer, store: store, concurrency: max(concurrency, 1), writeSem: make(chan struct{}, 1)}
}

// Run analyzes and imports files and returns the results in the order of files. Files already imported unchanged
// are skipped without analysis. Failures are logged per file and reported in the results.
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

// processFile analyzes and imports one file, unless it is already imported unchanged. It is the boundary where
// per-file failures are logged.
func (im *Importer) processFile(ctx context.Context, rawFilePath string) []Result {
	filePath := filepath.Clean(rawFilePath)
	fileLogger := logctx.From(ctx).With(slog.String("file", filePath))
	ctx = logctx.With(ctx, fileLogger)
	fileLogger.Log(ctx, logctx.LevelTrace, "Processing file")

	importedBeleg, findErr := im.findImportedBeleg(ctx, filePath)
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
	invoiceImported := false
	for i, document := range analysisResult.Documents {
		result := Result{File: filePath, Document: &document}
		docLogger := fileLogger.With(slog.Int("document", i+1))
		docLogger.DebugContext(ctx, "File analyzed, importing document")

		if invoiceImported && document.IsInvoice() {
			result.Err = ErrMultipleInvoices
		} else {
			result.Beleg, result.Err = im.importDocument(logctx.With(ctx, docLogger), filePath, &document)
			invoiceImported = invoiceImported || result.Err == nil
		}
		if result.Err != nil {
			docLogger.WarnContext(ctx, "Failed to import document", slog.Any("error", result.Err))
		} else {
			docLogger.DebugContext(ctx, "Document imported")
		}

		results = append(results, result)
	}

	return results
}

// findImportedBeleg returns the Beleg of the file at filePath if it is already imported unchanged, else nil.
func (im *Importer) findImportedBeleg(ctx context.Context, filePath string) (*belegmanager.Beleg, error) {
	if err := im.acquireDatabase(ctx); err != nil {
		return nil, err
	}
	defer im.releaseDatabase()

	return im.store.FindImportedBeleg(ctx, filePath)
}

// acquireDatabase waits for exclusive database access, see writeSem. The caller must call releaseDatabase.
func (im *Importer) acquireDatabase(ctx context.Context) error {
	select {
	case im.writeSem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("waiting for the database: %w", context.Cause(ctx))
	}
}

func (im *Importer) releaseDatabase() {
	<-im.writeSem
}

// importDocument imports one analyzed document within a single transaction. On any error the transaction is
// rolled back, which also removes a file already copied into the BelegManager directory.
func (im *Importer) importDocument(ctx context.Context, filePath string, document *docintel.Document) (_ *belegmanager.Beleg, err error) {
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
	// Rolls back on every error path and on panic; after a successful Commit it does nothing.
	defer func() { err = errors.Join(err, tx.Rollback()) }()

	beleg, err := importInTx(ctx, tx, filePath, document)
	if err != nil {
		return nil, err
	}
	logctx.From(ctx).DebugContext(ctx, "Transaction committed")

	return beleg, nil
}

// importInTx creates or updates the Beleg of document, links its categories and commits tx.
func importInTx(ctx context.Context, tx Tx, filePath string, document *docintel.Document) (*belegmanager.Beleg, error) {
	beleg, err := tx.CreateOrUpdateBeleg(ctx, filePath, belegData(document))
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
			continue // no category without a name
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
