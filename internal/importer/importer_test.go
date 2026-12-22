package importer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager/bmtest"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/docintel"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

const (
	docintelTestDataDir    = "../docintel/testdata"
	invoiceExampleFileName = "Azure DI example english invoice.png"
	testFile               = "a.pdf"
	testVendor             = "Vendor"
)

type analyzerFunc func(ctx context.Context, filePath string) (*docintel.AnalyzeResult, error)

func (f analyzerFunc) Analyze(ctx context.Context, filePath string) (*docintel.AnalyzeResult, error) {
	return f(ctx, filePath)
}

func fixtureAnalyzer(t *testing.T) analyzerFunc {
	t.Helper()

	content, readErr := os.ReadFile(filepath.Join(docintelTestDataDir, "di_result.json"))
	require.NoError(t, readErr)
	var status struct {
		AnalyzeResult *docintel.AnalyzeResult `json:"analyzeResult"`
	}
	require.NoError(t, json.Unmarshal(content, &status))

	return staticAnalyzer(status.AnalyzeResult)
}

func staticAnalyzer(result *docintel.AnalyzeResult) analyzerFunc {
	return func(context.Context, string) (*docintel.AnalyzeResult, error) { return result, nil }
}

func countingAnalyzer(analyzer analyzerFunc, calls *atomic.Int32) analyzerFunc {
	return func(ctx context.Context, filePath string) (*docintel.AnalyzeResult, error) {
		calls.Add(1)
		return analyzer(ctx, filePath)
	}
}

func invoiceResult(docTypes ...string) *docintel.AnalyzeResult {
	result := &docintel.AnalyzeResult{}
	for _, docType := range docTypes {
		result.Documents = append(result.Documents, docintel.Document{
			DocType:      docType,
			VendorName:   testVendor,
			CustomerName: "Customer\nStreet 1\n",
			InvoiceID:    "INV-1",
		})
	}

	return result
}

func openBelegManagerStore(t *testing.T) *belegmanager.Store {
	t.Helper()

	dataDir := t.TempDir()
	bmtest.CopyEmptyDatabase(t, dataDir)
	store, openErr := belegmanager.Open(t.Context(), dataDir)
	require.NoError(t, openErr)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })

	return store
}

func openDatabase(t *testing.T, store *belegmanager.Store) *sqlx.DB {
	t.Helper()

	return bmtest.OpenDB(t, store.DataDir())
}

func countRows(t *testing.T, db *sqlx.DB, table string) int {
	t.Helper()

	var count int
	require.NoError(t, db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM "+table).Scan(&count))

	return count
}

func linkedCategories(t *testing.T, db *sqlx.DB, beleg *belegmanager.Beleg) []string {
	t.Helper()

	rows, queryErr := db.QueryContext(t.Context(),
		"SELECT k.name FROM BmDoc_Kategorie k JOIN BmDoc_LinkTable l ON l.sourceUuid = k.uuid WHERE l.targetUuid = ? ORDER BY k.name",
		beleg.UUID)
	require.NoError(t, queryErr)
	defer func() { assert.NoError(t, rows.Close()) }()
	var names []string
	for rows.Next() {
		var name string
		require.NoError(t, rows.Scan(&name))
		names = append(names, name)
	}
	require.NoError(t, rows.Err())

	return names
}

func writeInputFile(t *testing.T, name, content string) string {
	t.Helper()

	return bmtest.WriteFile(t, t.TempDir(), name, content)
}

// TestImporter_importFiles_belegManager imports twice: the second run skips the file without analysis.
func TestImporter_importFiles_belegManager(t *testing.T) {
	store := openBelegManagerStore(t)
	db := openDatabase(t, store)
	invoiceFilePath := filepath.Join(docintelTestDataDir, invoiceExampleFileName)
	var analyzeCalls atomic.Int32
	im := New(countingAnalyzer(fixtureAnalyzer(t), &analyzeCalls), store, Options{Concurrency: 2})

	for run := range 2 {
		results := im.importFiles(t.Context(), []string{invoiceFilePath})

		require.Len(t, results, 1, "run %d", run)
		result := results[0]
		require.NoError(t, result.err, "run %d", run)
		assert.Equal(t, invoiceFilePath, result.file)
		assert.Equal(t, run == 1, result.skipped, "run %d", run)
		assert.Equal(t, run == 0, result.document != nil, "run %d", run)
		assert.EqualValues(t, 1, analyzeCalls.Load(), "run %d: only the first run analyzes the file", run)
		beleg := result.beleg
		require.NotNil(t, beleg)
		assert.EqualValues(t, 1, beleg.ID, "run %d must create or return the same Beleg", run)
		assert.Equal(t, "MICROSOFT AND CONTONSO PARTNERSHIP PR... from CONTOSO to MICROSOFT", beleg.Name)
		assert.Equal(t, "654123", *beleg.Number)
		assert.InEpsilon(t, 118368, *beleg.Amount, 0)
		assert.InEpsilon(t, 20.0, *beleg.VAT, 0)
		assert.Equal(t, "- MICROSOFT AND CONTONSO PARTNERSHIP PROMOTION VIDEO PO 99881234"+prefixInvoiceTotalConfidence+"0.95", *beleg.Comment)
		assert.Equal(t, "2023-01-15", *beleg.BelegDate)
		assert.Equal(t, 1, countRows(t, db, "BmDoc_Beleg"), "run %d", run)
		assert.Equal(t, 1, countRows(t, db, "BmDoc_Asset"), "run %d", run)
		assert.Equal(t, []string{"CONTOSO", "MICROSOFT"}, linkedCategories(t, db, beleg), "run %d", run)
	}
	assert.FileExists(t, filepath.Join(store.DataDir(), invoiceExampleFileName))
}

func TestImporter_importFiles_importsDocument(t *testing.T) {
	store := openBelegManagerStore(t)
	db := openDatabase(t, store)
	inputDir := filepath.Dir(writeInputFile(t, testFile, "invoice"))

	results := New(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice)), store, Options{Concurrency: 1}).
		importFiles(t.Context(), []string{inputDir + "/dir/../" + testFile})

	require.Len(t, results, 1)
	require.NoError(t, results[0].err)
	assert.False(t, results[0].skipped)
	assert.Equal(t, filepath.Join(inputDir, testFile), results[0].file, "the path is cleaned")
	beleg := results[0].beleg
	require.NotNil(t, beleg)
	assert.Equal(t, "Invoice INV-1 from Vendor to Customer Street 1 ", beleg.Name)
	assert.Equal(t, []string{"Customer, Street 1", testVendor}, linkedCategories(t, db, beleg))
	assert.Equal(t, 1, countRows(t, db, "BmDoc_Beleg"))
	assert.FileExists(t, filepath.Join(store.DataDir(), testFile))
}

// TestImporter_importFiles_rollsBackOnError fails at the vendor's category, which is deleted in BelegManager.
func TestImporter_importFiles_rollsBackOnError(t *testing.T) {
	store := openBelegManagerStore(t)
	db := openDatabase(t, store)
	_, insertErr := db.ExecContext(t.Context(),
		"INSERT INTO BmDoc_Kategorie (uuid, name, docType, deleteState) VALUES ('{00000000-0000-0000-0000-000000000001}', ?, 1, 1)",
		testVendor)
	require.NoError(t, insertErr)
	categoryCount := countRows(t, db, "BmDoc_Kategorie")

	results := New(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice)), store, Options{Concurrency: 1}).
		importFiles(t.Context(), []string{writeInputFile(t, testFile, "invoice")})

	require.Len(t, results, 1)
	require.ErrorContains(t, results[0].err, `failed to link category "Vendor"`)
	require.ErrorContains(t, results[0].err, "is deleted")
	assert.Nil(t, results[0].beleg)
	assert.NotNil(t, results[0].document, "the analyzed document is kept for the import log")
	assert.Zero(t, countRows(t, db, "BmDoc_Beleg"), "the transaction must be rolled back")
	assert.Zero(t, countRows(t, db, "BmDoc_Asset"))
	assert.Zero(t, countRows(t, db, "BmDoc_LinkTable"))
	assert.Equal(t, categoryCount, countRows(t, db, "BmDoc_Kategorie"), "the customer category must not be created")
	assert.NoFileExists(t, filepath.Join(store.DataDir(), testFile), "the copied file must be removed again")
}

func TestImporter_importFiles_skipsNonInvoices(t *testing.T) {
	store := openBelegManagerStore(t)

	results := New(staticAnalyzer(invoiceResult("receipt", docintel.DocTypeInvoice)), store, Options{Concurrency: 1}).
		importFiles(t.Context(), []string{writeInputFile(t, testFile, "invoice")})

	require.Len(t, results, 2, "one result per document")
	require.ErrorIs(t, results[0].err, errNotAnInvoice)
	require.ErrorContains(t, results[0].err, `"receipt"`)
	assert.Nil(t, results[0].beleg)
	require.NoError(t, results[1].err)
	assert.Equal(t, 1, countRows(t, openDatabase(t, store), "BmDoc_Beleg"), "only the invoice is imported")
}

// TestImporter_importFiles_singleWriter must not fail with "database is locked".
func TestImporter_importFiles_singleWriter(t *testing.T) {
	const fileCount = 8
	store := openBelegManagerStore(t)
	inputDir := t.TempDir()
	files := make([]string, fileCount)
	for i := range files {
		files[i] = bmtest.WriteFile(t, inputDir, fmt.Sprintf("invoice-%d.pdf", i), fmt.Sprintf("invoice %d", i))
	}

	results := New(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice)), store, Options{Concurrency: fileCount}).importFiles(t.Context(), files)

	require.Len(t, results, fileCount)
	for i, result := range results {
		assert.Equal(t, files[i], result.file, "results keep the order of the files")
		require.NoError(t, result.err)
	}
	db := openDatabase(t, store)
	assert.Equal(t, fileCount, countRows(t, db, "BmDoc_Beleg"))
	assert.Equal(t, fileCount, countRows(t, db, "BmDoc_Asset"))
}

func TestImporter_importFiles_importsOnlyTheFirstInvoiceOfAFile(t *testing.T) {
	store := openBelegManagerStore(t)
	var logs bytes.Buffer
	ctx := logctx.With(t.Context(), slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	filePath := writeInputFile(t, testFile, "invoice")

	results := New(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice, docintel.DocTypeInvoice)), store, Options{Concurrency: 1}).
		importFiles(ctx, []string{filePath})

	require.Len(t, results, 2)
	require.NoError(t, results[0].err)
	require.ErrorIs(t, results[1].err, errMultipleInvoices)
	assert.Nil(t, results[1].beleg)
	assert.Equal(t, 1, countRows(t, openDatabase(t, store), "BmDoc_Beleg"), "the second invoice must not overwrite the first")
	// Documents are numbered from 1 in the log; only the failed one is logged as warning.
	assert.Contains(t, logs.String(), `level=DEBUG msg="Document imported" file=`+filePath+" document=1\n")
	assert.Contains(t, logs.String(), `level=WARN msg="Failed to import document" file=`+filePath+` document=2 error="file contains more than one invoice`)
	assert.Equal(t, 1, strings.Count(logs.String(), "level=WARN"))
}

func TestImporter_importFiles_importsNoFurtherInvoiceAfterTheFirstFailed(t *testing.T) {
	store := openBelegManagerStore(t)
	db := openDatabase(t, store)
	const deletedVendor = "Deleted Vendor"
	_, insertErr := db.ExecContext(t.Context(),
		"INSERT INTO BmDoc_Kategorie (uuid, name, docType, deleteState) VALUES ('{00000000-0000-0000-0000-000000000001}', ?, 1, 1)",
		deletedVendor)
	require.NoError(t, insertErr)
	result := invoiceResult(docintel.DocTypeInvoice, docintel.DocTypeInvoice)
	result.Documents[0] = docintel.Document{DocType: docintel.DocTypeInvoice, VendorName: deletedVendor}

	results := New(staticAnalyzer(result), store, Options{Concurrency: 1}).importFiles(t.Context(), []string{writeInputFile(t, testFile, "invoice")})

	require.Len(t, results, 2)
	require.ErrorContains(t, results[0].err, "is deleted")
	require.ErrorIs(t, results[1].err, errMultipleInvoices)
	assert.Nil(t, results[1].beleg)
	assert.Zero(t, countRows(t, db, "BmDoc_Beleg"), "the second invoice must not be imported in place of the first")
}

func TestImporter_importFiles_reportsFilesWithoutDocument(t *testing.T) {
	store := openBelegManagerStore(t)
	filePath := writeInputFile(t, testFile, "invoice")

	results := New(staticAnalyzer(&docintel.AnalyzeResult{}), store, Options{Concurrency: 1}).importFiles(t.Context(), []string{filePath})

	require.Len(t, results, 1, "the file must appear in the import log")
	assert.Equal(t, filePath, results[0].file)
	require.ErrorIs(t, results[0].err, errNoDocument)
	assert.Zero(t, countRows(t, openDatabase(t, store), "BmDoc_Asset"))
}

func TestImporter_importFiles_skipsAlreadyImportedFile(t *testing.T) {
	store := openBelegManagerStore(t)
	importedFile := writeInputFile(t, testFile, "invoice")
	newFile := writeInputFile(t, "b.pdf", "other invoice")
	firstResults := New(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice)), store, Options{Concurrency: 1}).importFiles(t.Context(), []string{importedFile})
	require.NoError(t, firstResults[0].err)
	var analyzeCalls atomic.Int32

	results := New(countingAnalyzer(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice)), &analyzeCalls), store, Options{Concurrency: 1}).
		importFiles(t.Context(), []string{importedFile, newFile})

	require.Len(t, results, 2)
	assert.Equal(t, importResult{file: importedFile, beleg: firstResults[0].beleg, skipped: true}, results[0])
	require.NoError(t, results[1].err)
	assert.False(t, results[1].skipped)
	assert.NotEqual(t, firstResults[0].beleg.ID, results[1].beleg.ID)
	assert.EqualValues(t, 1, analyzeCalls.Load(), "only the new file is analyzed")
}

// TestImporter_importFiles_lookupFailureFailsFile removes the imported copy, so that the lookup cannot compare content.
func TestImporter_importFiles_lookupFailureFailsFile(t *testing.T) {
	store := openBelegManagerStore(t)
	filePath := writeInputFile(t, testFile, "invoice")
	var analyzeCalls atomic.Int32
	im := New(countingAnalyzer(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice)), &analyzeCalls), store, Options{Concurrency: 1})
	require.NoError(t, im.importFiles(t.Context(), []string{filePath})[0].err)
	require.NoError(t, os.Remove(filePath))

	results := im.importFiles(t.Context(), []string{filePath})

	require.Len(t, results, 1)
	require.ErrorIs(t, results[0].err, os.ErrNotExist)
	assert.False(t, results[0].skipped)
	assert.Nil(t, results[0].beleg)
	assert.EqualValues(t, 1, analyzeCalls.Load(), "a file must not be analyzed if the lookup failed")
}

func TestImporter_importFiles_fileRemovedDuringAnalysis(t *testing.T) {
	store := openBelegManagerStore(t)
	analyzer := analyzerFunc(func(_ context.Context, filePath string) (*docintel.AnalyzeResult, error) {
		return invoiceResult(docintel.DocTypeInvoice), os.Remove(filePath)
	})

	results := New(analyzer, store, Options{Concurrency: 1}).importFiles(t.Context(), []string{writeInputFile(t, testFile, "invoice")})

	require.Len(t, results, 1)
	require.ErrorIs(t, results[0].err, os.ErrNotExist)
	assert.Nil(t, results[0].beleg)
	db := openDatabase(t, store)
	assert.Zero(t, countRows(t, db, "BmDoc_Asset"))
	assert.Zero(t, countRows(t, db, "BmDoc_Beleg"))
}

func TestImporter_importFiles_boundedConcurrency(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const concurrency = 2
		const fileCount = 6
		store := openBelegManagerStore(t)

		var inFlight, maxInFlight atomic.Int32
		analyzer := analyzerFunc(func(context.Context, string) (*docintel.AnalyzeResult, error) {
			current := inFlight.Add(1)
			defer inFlight.Add(-1)
			for {
				observedMax := maxInFlight.Load()
				if current <= observedMax || maxInFlight.CompareAndSwap(observedMax, current) {
					break
				}
			}
			time.Sleep(time.Second) // virtual time within the synctest bubble
			return nil, errors.New("analysis failed")
		})

		filesToImport := make([]string, fileCount)
		for i := range filesToImport {
			filesToImport[i] = fmt.Sprintf("invoice-%d.pdf", i)
		}

		results := New(analyzer, store, Options{Concurrency: concurrency}).importFiles(t.Context(), filesToImport)

		require.Len(t, results, fileCount, "one result per file must be collected")
		for i, result := range results {
			assert.Equal(t, filesToImport[i], result.file, "results keep the order of the files")
			assert.Nil(t, result.beleg)
			require.EqualError(t, result.err, "analysis failed")
		}
		assert.EqualValues(t, concurrency, maxInFlight.Load(), "at most %d documents may be analyzed concurrently", concurrency)
	})
}
