package hermine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/jmoiron/sqlx"
	log "github.com/sirupsen/logrus"
	"golang.org/x/sync/errgroup"
)

// DIConfig configures the access to Azure AI Document Intelligence.
type DIConfig struct {
	Endpoint string
	Key      string
	// Timeout is the overall deadline for analyzing one document (upload and polling). <= 0 means no deadline.
	Timeout time.Duration
}

// ProcessFiles analyzes filesToImport with Document Intelligence, at most concurrency files at a time,
// imports the results into the BelegManager database and writes a CSV log into belegManagerDirectory.
func ProcessFiles(ctx context.Context, db *sqlx.DB, diConfig DIConfig, concurrency int, belegManagerDirectory *os.File, filesToImport []string) {
	client := newDIClient(diConfig)
	pdds := gatherResultsFromProcessingFiles(ctx, db, client, concurrency, belegManagerDirectory, filesToImport)
	logToCsv(belegManagerDirectory, pdds)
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

func processFile(ctx context.Context, db *sqlx.DB, dbSemaphore chan struct{}, client *diClient, belegManagerDirectory *os.File, rawPathOfFileToImport string) []*processingDoneData {
	pathOfFileToImport := filepath.Clean(rawPathOfFileToImport)
	pathOfFileToImportBaseName := filepath.Base(pathOfFileToImport)
	fileLogger := log.
		WithField("file_to_import_base_name", pathOfFileToImportBaseName).
		WithField("file_to_import_full_path", pathOfFileToImport)
	fileLogger.Tracef("Processing %s...", pathOfFileToImportBaseName)

	analysisResult, arErr := client.enqueueAnalysisAndWaitForCompletion(ctx, fileLogger, pathOfFileToImport)
	if arErr != nil {
		fileLogger.WithError(arErr).Warn("Failed to analyze file")
		pdd := processingDoneData{pathOfFileToImport: pathOfFileToImport}
		return []*processingDoneData{&pdd}
	}

	pdds := make([]*processingDoneData, 0, len(analysisResult.Documents))
	for i, documentFromAnalysis := range analysisResult.Documents {
		pdd := processingDoneData{pathOfFileToImport: pathOfFileToImport, doc: &documentFromAnalysis}
		fileLogger.Debugf("%s analyzed, importing document nr %d...", pathOfFileToImportBaseName, i+1)

		if beleg, importErr := importIntoBelegManager(ctx, fileLogger, db, dbSemaphore, belegManagerDirectory, pathOfFileToImport, documentFromAnalysis); importErr == nil {
			pdd.beleg = beleg
			fileLogger.Debugf("Document nr %d from %s imported", i+1, pathOfFileToImportBaseName)
		} else {
			fileLogger.WithError(importErr).Warn("Failed to import file")
		}

		pdds = append(pdds, &pdd)
	}

	return pdds
}

// importIntoBelegManager imports one analysed document within a single transaction. On any error the
// transaction is rolled back and a file already copied into the BelegManager directory is removed again.
func importIntoBelegManager(ctx context.Context, logger *log.Entry, db *sqlx.DB, dbSemaphore chan struct{}, belegManagerDirectory *os.File, pathOfFileToImport string, analysedDocument diDocument) (*bmDocBeleg, error) {
	if documentIsNoInvoiceErr := diDocumentIsTypeInvoice(logger, analysedDocument); documentIsNoInvoiceErr != nil {
		return nil, documentIsNoInvoiceErr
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

	beleg, copiedFilePath, err := importInTransaction(logger, tx, belegManagerDirectory, pathOfFileToImport, analysedDocument)
	if err == nil {
		if commitErr := tx.Commit(); commitErr != nil {
			err = fmt.Errorf("failed to commit transaction: %w", commitErr)
		}
	}
	if err != nil {
		if copiedFilePath != "" {
			_ = removeFile(logger, copiedFilePath)
		}
		return nil, err
	}
	logger.Debug("Transaction committed")

	return beleg, nil
}

// importInTransaction creates or updates the Beleg and links its categories. The returned copiedFilePath is
// non-empty if the file to import was copied into the BelegManager directory, also on error.
func importInTransaction(logger *log.Entry, tx *sqlx.Tx, belegManagerDirectory *os.File, pathOfFileToImport string, analysedDocument diDocument) (*bmDocBeleg, string, error) {
	repo := newRepository(tx)
	beleg, copiedFilePath, err := repo.createOrUpdateBeleg(logger, belegManagerDirectory, pathOfFileToImport, analysedDocument)
	if err != nil {
		return nil, copiedFilePath, err
	}

	if linkCustomerCategoryErr := repo.linkCategoryToBeleg(logger, analysedDocument, fieldCustomerName, beleg); linkCustomerCategoryErr != nil {
		return nil, copiedFilePath, fmt.Errorf("failed to link customer category: %w", linkCustomerCategoryErr)
	}
	if linkVendorCategoryErr := repo.linkCategoryToBeleg(logger, analysedDocument, fieldVendorName, beleg); linkVendorCategoryErr != nil {
		return nil, copiedFilePath, fmt.Errorf("failed to link vendor category: %w", linkVendorCategoryErr)
	}

	return beleg, copiedFilePath, nil
}
