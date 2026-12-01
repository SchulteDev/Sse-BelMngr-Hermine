package hermine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
	"github.com/jmoiron/sqlx"
	"golang.org/x/sync/errgroup"
)

// ErrNotAnInvoice is returned for analyzed documents that Document Intelligence did not classify as invoice.
var ErrNotAnInvoice = errors.New("document is not an invoice")

// DIConfig configures the access to Azure AI Document Intelligence.
type DIConfig struct {
	Endpoint string
	Key      string
	// Timeout is the overall deadline for analyzing one document (upload and polling). <= 0 means no deadline.
	Timeout time.Duration
}

// ProcessFiles analyzes filesToImport with Document Intelligence, at most concurrency files at a time,
// imports the results into the BelegManager database and writes a CSV log into belegManagerDirectory.
func ProcessFiles(ctx context.Context, db *sqlx.DB, diConfig DIConfig, concurrency int, belegManagerDirectory *os.File, filesToImport []string) error {
	client := newDIClient(diConfig)
	pdds := gatherResultsFromProcessingFiles(ctx, db, client, concurrency, belegManagerDirectory, filesToImport)
	return logToCsv(ctx, belegManagerDirectory, pdds)
}

func gatherResultsFromProcessingFiles(ctx context.Context, db *sqlx.DB, client *diClient, concurrency int, belegManagerDirectory *os.File, filesToImport []string) []*processingDoneData {
	dbSemaphore := make(chan struct{}, 1)
	resultsPerFile := make([][]*processingDoneData, len(filesToImport))

	var g errgroup.Group
	g.SetLimit(max(concurrency, 1))
	for i, pathOfFileToImport := range filesToImport {
		g.Go(func() error {
			resultsPerFile[i] = processFile(ctx, db, dbSemaphore, client, belegManagerDirectory, pathOfFileToImport)
			return nil
		})
	}
	_ = g.Wait() // processFile reports failures per file in its results, never as error

	var pdds []*processingDoneData
	for _, r := range resultsPerFile {
		pdds = append(pdds, r...)
	}

	return pdds
}

// processFile analyzes and imports one file. It is the boundary where per-file failures are logged.
func processFile(ctx context.Context, db *sqlx.DB, dbSemaphore chan struct{}, client *diClient, belegManagerDirectory *os.File, rawPathOfFileToImport string) []*processingDoneData {
	pathOfFileToImport := filepath.Clean(rawPathOfFileToImport)
	fileLogger := logctx.From(ctx).With(slog.String("file", pathOfFileToImport))
	ctx = logctx.With(ctx, fileLogger)
	fileLogger.Log(ctx, logctx.LevelTrace, "Processing file")

	analysisResult, arErr := client.enqueueAnalysisAndWaitForCompletion(ctx, pathOfFileToImport)
	if arErr != nil {
		fileLogger.WarnContext(ctx, "Failed to analyze file", slog.Any("error", arErr))
		pdd := processingDoneData{pathOfFileToImport: pathOfFileToImport}
		return []*processingDoneData{&pdd}
	}

	pdds := make([]*processingDoneData, 0, len(analysisResult.Documents))
	for i, documentFromAnalysis := range analysisResult.Documents {
		pdd := processingDoneData{pathOfFileToImport: pathOfFileToImport, doc: &documentFromAnalysis}
		docLogger := fileLogger.With(slog.Int("document", i+1))
		docLogger.DebugContext(ctx, "File analyzed, importing document")

		if beleg, importErr := importIntoBelegManager(logctx.With(ctx, docLogger), db, dbSemaphore, belegManagerDirectory, pathOfFileToImport, documentFromAnalysis); importErr == nil {
			pdd.beleg = beleg
			docLogger.DebugContext(ctx, "Document imported")
		} else {
			docLogger.WarnContext(ctx, "Failed to import document", slog.Any("error", importErr))
		}

		pdds = append(pdds, &pdd)
	}

	return pdds
}

// importIntoBelegManager imports one analysed document within a single transaction. On any error the
// transaction is rolled back and a file already copied into the BelegManager directory is removed again.
func importIntoBelegManager(ctx context.Context, db *sqlx.DB, dbSemaphore chan struct{}, belegManagerDirectory *os.File, pathOfFileToImport string, analysedDocument diDocument) (*bmDocBeleg, error) {
	if !analysedDocument.isTypeInvoice() {
		return nil, fmt.Errorf("%w, but %q", ErrNotAnInvoice, analysedDocument.DocType)
	}

	// Block if another transaction is in progress, release 'dbSemaphore' via defer.
	dbSemaphore <- struct{}{}
	defer func() {
		<-dbSemaphore
	}()

	tx, beginTxErr := db.BeginTxx(ctx, nil)
	if beginTxErr != nil {
		return nil, fmt.Errorf("failed to begin database transaction: %w", beginTxErr)
	}
	// Rolls back on every error path and on panic; after a successful Commit it is a no-op returning sql.ErrTxDone.
	defer func() { _ = tx.Rollback() }()

	beleg, copiedFilePath, err := importInTransaction(ctx, tx, belegManagerDirectory, pathOfFileToImport, analysedDocument)
	if err == nil {
		if commitErr := tx.Commit(); commitErr != nil {
			err = fmt.Errorf("failed to commit transaction: %w", commitErr)
		}
	}
	if err != nil {
		if copiedFilePath != "" {
			if removeErr := os.Remove(copiedFilePath); removeErr != nil {
				err = errors.Join(err, fmt.Errorf("failed to remove copied file: %w", removeErr))
			}
		}
		return nil, err
	}
	logctx.From(ctx).DebugContext(ctx, "Transaction committed")

	return beleg, nil
}

// importInTransaction creates or updates the Beleg and links its categories. The returned copiedFilePath is
// non-empty if the file to import was copied into the BelegManager directory, also on error.
func importInTransaction(ctx context.Context, tx *sqlx.Tx, belegManagerDirectory *os.File, pathOfFileToImport string, analysedDocument diDocument) (*bmDocBeleg, string, error) {
	repo := newRepository(tx)
	beleg, copiedFilePath, err := repo.createOrUpdateBeleg(ctx, belegManagerDirectory, pathOfFileToImport, analysedDocument)
	if err != nil {
		return nil, copiedFilePath, err
	}

	customer := analysedDocument.getContentFieldCommaSeparated(fieldCustomerName)
	if err := repo.linkCategoryToBeleg(ctx, customer, beleg); err != nil {
		return nil, copiedFilePath, fmt.Errorf("failed to link customer category: %w", err)
	}
	vendor := analysedDocument.getContentFieldCommaSeparated(fieldVendorName)
	if err := repo.linkCategoryToBeleg(ctx, vendor, beleg); err != nil {
		return nil, copiedFilePath, fmt.Errorf("failed to link vendor category: %w", err)
	}

	return beleg, copiedFilePath, nil
}
