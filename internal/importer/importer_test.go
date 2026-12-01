package importer

import (
	"bytes"
	"context"
	"database/sql"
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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/docintel"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

const (
	docintelTestDataDir     = "../docintel/testdata"
	belegManagerTestDataDir = "../belegmanager/testdata"
	invoiceExampleFileName  = "Azure DI example english invoice.png"
	testFile                = "a.pdf"
	testVendor              = "Vendor"
)

// analyzerFunc adapts a function to Analyzer.
type analyzerFunc func(ctx context.Context, filePath string) (*docintel.AnalyzeResult, error)

func (f analyzerFunc) Analyze(ctx context.Context, filePath string) (*docintel.AnalyzeResult, error) {
	return f(ctx, filePath)
}

// fixtureAnalyzer returns the analysis of the example invoice for every file.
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

// staticAnalyzer returns result for every file.
func staticAnalyzer(result *docintel.AnalyzeResult) analyzerFunc {
	return func(context.Context, string) (*docintel.AnalyzeResult, error) { return result, nil }
}

// countingAnalyzer returns result for every file and counts the calls.
func countingAnalyzer(result *docintel.AnalyzeResult, calls *atomic.Int32) analyzerFunc {
	return func(context.Context, string) (*docintel.AnalyzeResult, error) {
		calls.Add(1)
		return result, nil
	}
}

// invoiceResult returns an analysis with one document per docType, each with vendor, customer and invoice ID.
func invoiceResult(docTypes ...string) *docintel.AnalyzeResult {
	result := &docintel.AnalyzeResult{}
	for _, docType := range docTypes {
		result.Documents = append(result.Documents, docintel.Document{
			DocType: docType,
			Fields: map[string]docintel.Field{
				docintel.FieldVendorName:   {Content: testVendor},
				docintel.FieldCustomerName: {Content: "Customer\nStreet 1\n"},
				docintel.FieldInvoiceID:    {Content: "INV-1"},
			},
		})
	}

	return result
}

// openBelegManagerStore copies the empty BelegManager database into a new data directory and opens it.
func openBelegManagerStore(t *testing.T) *belegmanager.Store {
	t.Helper()

	content, readErr := os.ReadFile(filepath.Join(belegManagerTestDataDir, "BelegManager_empty.db4"))
	require.NoError(t, readErr)
	dataDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dataDir, belegmanager.DatabaseFileName), content, 0o600))

	store, openErr := belegmanager.Open(t.Context(), dataDir)
	require.NoError(t, openErr)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })

	return store
}

// openDatabase opens a second connection to the database of store, for setting up and checking its contents.
func openDatabase(t *testing.T, store *belegmanager.Store) *sql.DB {
	t.Helper()

	db, openErr := sql.Open("sqlite", "file:"+filepath.Join(store.DataDir(), belegmanager.DatabaseFileName))
	require.NoError(t, openErr)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	return db
}

// countRows returns the number of rows in table.
func countRows(t *testing.T, db *sql.DB, table string) int {
	t.Helper()

	var count int
	require.NoError(t, db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM "+table).Scan(&count))

	return count
}

// linkedCategories returns the names of the categories linked to beleg.
func linkedCategories(t *testing.T, db *sql.DB, beleg *belegmanager.Beleg) []string {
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

// writeInputFile writes a file to import into a new temporary directory and returns its path.
func writeInputFile(t *testing.T, name, content string) string {
	t.Helper()

	filePath := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(filePath, []byte(content), 0o600))

	return filePath
}

// TestImporter_Run_belegManager imports the example invoice into the empty BelegManager database twice:
// the first run analyzes it and creates the Beleg, the second one skips it without analysis.
func TestImporter_Run_belegManager(t *testing.T) {
	store := openBelegManagerStore(t)
	db := openDatabase(t, store)
	invoiceFilePath := filepath.Join(docintelTestDataDir, invoiceExampleFileName)
	var analyzeCalls atomic.Int32
	analyzer := fixtureAnalyzer(t)
	countingFixtureAnalyzer := analyzerFunc(func(ctx context.Context, filePath string) (*docintel.AnalyzeResult, error) {
		analyzeCalls.Add(1)
		return analyzer(ctx, filePath)
	})
	im := New(countingFixtureAnalyzer, store, 2)

	for run := range 2 {
		results := im.Run(t.Context(), []string{invoiceFilePath})

		require.Len(t, results, 1, "run %d", run)
		result := results[0]
		require.NoError(t, result.Err, "run %d", run)
		assert.Equal(t, invoiceFilePath, result.File)
		assert.Equal(t, run == 1, result.Skipped, "run %d", run)
		assert.Equal(t, run == 0, result.Document != nil, "run %d", run)
		assert.EqualValues(t, 1, analyzeCalls.Load(), "run %d: only the first run analyzes the file", run)
		beleg := result.Beleg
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

func TestImporter_Run_importsDocument(t *testing.T) {
	store := openBelegManagerStore(t)
	db := openDatabase(t, store)
	inputDir := filepath.Dir(writeInputFile(t, testFile, "invoice"))

	results := New(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice)), store, 1).
		Run(t.Context(), []string{inputDir + "/dir/../" + testFile})

	require.Len(t, results, 1)
	require.NoError(t, results[0].Err)
	assert.False(t, results[0].Skipped)
	assert.Equal(t, filepath.Join(inputDir, testFile), results[0].File, "the path is cleaned")
	beleg := results[0].Beleg
	require.NotNil(t, beleg)
	assert.Equal(t, "Invoice INV-1 from Vendor to Customer Street 1 ", beleg.Name)
	assert.Equal(t, []string{"Customer, Street 1", testVendor}, linkedCategories(t, db, beleg))
	assert.Equal(t, 1, countRows(t, db, "BmDoc_Beleg"))
	assert.FileExists(t, filepath.Join(store.DataDir(), testFile))
}

// TestImporter_Run_rollsBackOnError fails the import after the file was copied and the Beleg and the customer
// category were written: the vendor's category is deleted in BelegManager.
func TestImporter_Run_rollsBackOnError(t *testing.T) {
	store := openBelegManagerStore(t)
	db := openDatabase(t, store)
	_, insertErr := db.ExecContext(t.Context(),
		"INSERT INTO BmDoc_Kategorie (uuid, name, docType, deleteState) VALUES ('{00000000-0000-0000-0000-000000000001}', ?, 1, 1)",
		testVendor)
	require.NoError(t, insertErr)
	categoryCount := countRows(t, db, "BmDoc_Kategorie")

	results := New(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice)), store, 1).
		Run(t.Context(), []string{writeInputFile(t, testFile, "invoice")})

	require.Len(t, results, 1)
	require.ErrorContains(t, results[0].Err, "failed to link vendor category")
	require.ErrorContains(t, results[0].Err, "is deleted")
	assert.Nil(t, results[0].Beleg)
	assert.NotNil(t, results[0].Document, "the analyzed document is kept for the import log")
	assert.Zero(t, countRows(t, db, "BmDoc_Beleg"), "the transaction must be rolled back")
	assert.Zero(t, countRows(t, db, "BmDoc_Asset"))
	assert.Zero(t, countRows(t, db, "BmDoc_LinkTable"))
	assert.Equal(t, categoryCount, countRows(t, db, "BmDoc_Kategorie"), "the customer category must not be created")
	assert.NoFileExists(t, filepath.Join(store.DataDir(), testFile), "the copied file must be removed again")
}

func TestImporter_Run_skipsNonInvoices(t *testing.T) {
	store := openBelegManagerStore(t)

	results := New(staticAnalyzer(invoiceResult("receipt", docintel.DocTypeInvoice)), store, 1).
		Run(t.Context(), []string{writeInputFile(t, testFile, "invoice")})

	require.Len(t, results, 2, "one result per document")
	require.ErrorIs(t, results[0].Err, ErrNotAnInvoice)
	require.ErrorContains(t, results[0].Err, `"receipt"`)
	assert.Nil(t, results[0].Beleg)
	require.NoError(t, results[1].Err)
	assert.Equal(t, 1, countRows(t, openDatabase(t, store), "BmDoc_Beleg"), "only the invoice is imported")
}

// TestImporter_Run_singleWriter imports many files concurrently: all of them must be imported without errors
// such as "database is locked".
func TestImporter_Run_singleWriter(t *testing.T) {
	const fileCount = 8
	store := openBelegManagerStore(t)
	inputDir := t.TempDir()
	files := make([]string, fileCount)
	for i := range files {
		files[i] = filepath.Join(inputDir, fmt.Sprintf("invoice-%d.pdf", i))
		require.NoError(t, os.WriteFile(files[i], fmt.Appendf(nil, "invoice %d", i), 0o600))
	}

	results := New(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice)), store, fileCount).Run(t.Context(), files)

	require.Len(t, results, fileCount)
	for i, result := range results {
		assert.Equal(t, files[i], result.File, "results keep the order of the files")
		require.NoError(t, result.Err)
	}
	db := openDatabase(t, store)
	assert.Equal(t, fileCount, countRows(t, db, "BmDoc_Beleg"))
	assert.Equal(t, fileCount, countRows(t, db, "BmDoc_Asset"))
}

func TestImporter_Run_importsOnlyTheFirstInvoiceOfAFile(t *testing.T) {
	store := openBelegManagerStore(t)
	var logs bytes.Buffer
	ctx := logctx.With(t.Context(), slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	filePath := writeInputFile(t, testFile, "invoice")

	results := New(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice, docintel.DocTypeInvoice)), store, 1).
		Run(ctx, []string{filePath})

	require.Len(t, results, 2)
	require.NoError(t, results[0].Err)
	require.ErrorIs(t, results[1].Err, ErrMultipleInvoices)
	assert.Nil(t, results[1].Beleg)
	assert.Equal(t, 1, countRows(t, openDatabase(t, store), "BmDoc_Beleg"), "the second invoice must not overwrite the first")
	// Documents are numbered from 1 in the log; only the failed one is logged as warning.
	assert.Contains(t, logs.String(), `level=DEBUG msg="Document imported" file=`+filePath+" document=1\n")
	assert.Contains(t, logs.String(), `level=WARN msg="Failed to import document" file=`+filePath+` document=2 error="file contains more than one invoice`)
	assert.Equal(t, 1, strings.Count(logs.String(), "level=WARN"))
}

func TestImporter_Run_reportsFilesWithoutDocument(t *testing.T) {
	store := openBelegManagerStore(t)
	filePath := writeInputFile(t, testFile, "invoice")

	results := New(staticAnalyzer(&docintel.AnalyzeResult{}), store, 1).Run(t.Context(), []string{filePath})

	require.Len(t, results, 1, "the file must appear in the import log")
	assert.Equal(t, filePath, results[0].File)
	require.ErrorIs(t, results[0].Err, ErrNoDocument)
	assert.Zero(t, countRows(t, openDatabase(t, store), "BmDoc_Asset"))
}

func TestImporter_Run_skipsCategoriesWithoutName(t *testing.T) {
	store := openBelegManagerStore(t)
	result := invoiceResult(docintel.DocTypeInvoice)
	delete(result.Documents[0].Fields, docintel.FieldCustomerName)

	results := New(staticAnalyzer(result), store, 1).Run(t.Context(), []string{writeInputFile(t, testFile, "invoice")})

	require.NoError(t, results[0].Err)
	assert.Equal(t, []string{testVendor}, linkedCategories(t, openDatabase(t, store), results[0].Beleg), "only the vendor is linked")
}

// TestImporter_Run_skipsAlreadyImportedFile runs an imported and a new file: only the new one is analyzed.
func TestImporter_Run_skipsAlreadyImportedFile(t *testing.T) {
	store := openBelegManagerStore(t)
	importedFile := writeInputFile(t, testFile, "invoice")
	newFile := writeInputFile(t, "b.pdf", "other invoice")
	firstResults := New(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice)), store, 1).Run(t.Context(), []string{importedFile})
	require.NoError(t, firstResults[0].Err)
	var analyzeCalls atomic.Int32

	results := New(countingAnalyzer(invoiceResult(docintel.DocTypeInvoice), &analyzeCalls), store, 1).
		Run(t.Context(), []string{importedFile, newFile})

	require.Len(t, results, 2)
	assert.Equal(t, Result{File: importedFile, Beleg: firstResults[0].Beleg, Skipped: true}, results[0])
	require.NoError(t, results[1].Err)
	assert.False(t, results[1].Skipped)
	assert.NotEqual(t, firstResults[0].Beleg.ID, results[1].Beleg.ID)
	assert.EqualValues(t, 1, analyzeCalls.Load(), "only the new file is analyzed")
}

// TestImporter_Run_linksUnassignedAsset imports a file BelegManager already holds without a Beleg: the new Beleg is
// linked to that asset, and the file is not copied again.
func TestImporter_Run_linksUnassignedAsset(t *testing.T) {
	store := openBelegManagerStore(t)
	db := openDatabase(t, store)
	require.NoError(t, os.WriteFile(filepath.Join(store.DataDir(), testFile), []byte("invoice"), 0o600))
	const assetUUID = "{00000000-0000-0000-0000-000000000002}"
	_, insertErr := db.ExecContext(t.Context(),
		"INSERT INTO BmDoc_Asset (uuid, name, docType, deleteState, internalPath) VALUES (?, ?, 4, 0, ?)",
		assetUUID, testFile, testFile)
	require.NoError(t, insertErr)

	results := New(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice)), store, 1).
		Run(t.Context(), []string{writeInputFile(t, testFile, "invoice")})

	require.Len(t, results, 1)
	require.NoError(t, results[0].Err)
	assert.Equal(t, 1, countRows(t, db, "BmDoc_Asset"), "no new asset")
	var linkedAssets int
	require.NoError(t, db.QueryRowContext(t.Context(),
		"SELECT COUNT(*) FROM BmDoc_LinkTable WHERE sourceUuid = ? AND targetUuid = ?", assetUUID, results[0].Beleg.UUID).
		Scan(&linkedAssets))
	assert.Equal(t, 1, linkedAssets)
}

// TestImporter_Run_lookupFailureFailsFile removes an imported file before it is imported again: the lookup cannot
// compare its content.
func TestImporter_Run_lookupFailureFailsFile(t *testing.T) {
	store := openBelegManagerStore(t)
	filePath := writeInputFile(t, testFile, "invoice")
	var analyzeCalls atomic.Int32
	im := New(countingAnalyzer(invoiceResult(docintel.DocTypeInvoice), &analyzeCalls), store, 1)
	require.NoError(t, im.Run(t.Context(), []string{filePath})[0].Err)
	require.NoError(t, os.Remove(filePath))

	results := im.Run(t.Context(), []string{filePath})

	require.Len(t, results, 1)
	require.ErrorIs(t, results[0].Err, os.ErrNotExist)
	assert.False(t, results[0].Skipped)
	assert.Nil(t, results[0].Beleg)
	assert.EqualValues(t, 1, analyzeCalls.Load(), "a file must not be analyzed if the lookup failed")
}

// TestImporter_Run_fileRemovedDuringAnalysis fails the import because the file cannot be copied anymore.
func TestImporter_Run_fileRemovedDuringAnalysis(t *testing.T) {
	store := openBelegManagerStore(t)
	analyzer := analyzerFunc(func(_ context.Context, filePath string) (*docintel.AnalyzeResult, error) {
		return invoiceResult(docintel.DocTypeInvoice), os.Remove(filePath)
	})

	results := New(analyzer, store, 1).Run(t.Context(), []string{writeInputFile(t, testFile, "invoice")})

	require.Len(t, results, 1)
	require.ErrorIs(t, results[0].Err, os.ErrNotExist)
	assert.Nil(t, results[0].Beleg)
	db := openDatabase(t, store)
	assert.Zero(t, countRows(t, db, "BmDoc_Asset"))
	assert.Zero(t, countRows(t, db, "BmDoc_Beleg"))
}

// TestImporter_Run_importWaitsForTheDatabase cancels the run while another file holds the database after the
// analysis.
func TestImporter_Run_importWaitsForTheDatabase(t *testing.T) {
	store := openBelegManagerStore(t)
	ctx, cancel := context.WithCancel(t.Context())
	var im *Importer
	analyzer := analyzerFunc(func(context.Context, string) (*docintel.AnalyzeResult, error) {
		im.dbSem <- struct{}{} // another file holds the database
		cancel()
		return invoiceResult(docintel.DocTypeInvoice), nil
	})
	im = New(analyzer, store, 1)

	results := im.Run(ctx, []string{writeInputFile(t, testFile, "invoice")})

	require.Len(t, results, 1)
	require.ErrorIs(t, results[0].Err, context.Canceled)
	require.ErrorContains(t, results[0].Err, "waiting for the database")
	assert.NotNil(t, results[0].Document)
	assert.Zero(t, countRows(t, openDatabase(t, store), "BmDoc_Beleg"))
}

func TestImporter_Run_lookupWaitsForTheDatabase(t *testing.T) {
	store := openBelegManagerStore(t)
	var analyzeCalls atomic.Int32
	im := New(countingAnalyzer(invoiceResult(docintel.DocTypeInvoice), &analyzeCalls), store, 1)
	im.dbSem <- struct{}{} // another file holds the database
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	results := im.Run(ctx, []string{writeInputFile(t, testFile, "invoice")})

	require.Len(t, results, 1)
	require.ErrorIs(t, results[0].Err, context.Canceled)
	require.ErrorContains(t, results[0].Err, "waiting for the database")
	assert.Zero(t, analyzeCalls.Load())
}

func TestImporter_Run_boundedConcurrency(t *testing.T) {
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

		results := New(analyzer, store, concurrency).Run(t.Context(), filesToImport)

		require.Len(t, results, fileCount, "one result per file must be collected")
		for i, result := range results {
			assert.Equal(t, filesToImport[i], result.File, "results keep the order of the files")
			assert.Nil(t, result.Beleg)
			require.EqualError(t, result.Err, "analysis failed")
		}
		assert.EqualValues(t, concurrency, maxInFlight.Load(), "at most %d documents may be analyzed concurrently", concurrency)
	})
}
