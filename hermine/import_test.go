package hermine

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	log "github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	documentAnalysisExampleResultFileName = "di_result.json"
	invoiceExampleFileName                = "Azure DI example english invoice.png"
	testDataDirectoryName                 = "testdata"

	testVendorMicrosoft = "MICROSOFT"
	testVendorContoso   = "CONTOSO"
	testInvoiceDate     = "2023-01-15"
)

func Test_importIntoBelegManager(t *testing.T) {
	// given
	useFakeClock(t, time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC), time.Second)
	dbSemaphore := make(chan struct{}, 1)
	testLogger, _ := newDebuggingNullLogger(t)
	testLoggerEntry := testLogger.WithField("test", t.Name())

	tempDir := openTempDir(t)
	database := openDatabaseFixture(t)
	invoiceAbsFilePath, diAr := getDiResultFixture(t)

	// when
	importedBeleg, importErrInsert := importIntoBelegManager(t.Context(), testLoggerEntry, database, dbSemaphore, tempDir, invoiceAbsFilePath, diAr.AnalyzeResult.Documents[0])
	require.NoError(t, importErrInsert)

	// then
	createdBeleg := assertBelegCreated(t, testLoggerEntry, database, tempDir, importedBeleg, invoiceAbsFilePath)

	// when
	reimportedBeleg, importErrUpdate := importIntoBelegManager(t.Context(), testLoggerEntry, database, dbSemaphore, tempDir, invoiceAbsFilePath, diAr.AnalyzeResult.Documents[0])
	require.NoError(t, importErrUpdate)

	// then
	assertBelegUpdate(t, testLoggerEntry, database, createdBeleg, reimportedBeleg)
}

// Test_importIntoBelegManager_rollbackOnError forces an error after the BmDoc_Asset, BmDoc_Beleg, the customer's
// BmDoc_Kategorie and the links have been inserted: the vendor's category name exists twice.
func Test_importIntoBelegManager_rollbackOnError(t *testing.T) {
	// given
	dbSemaphore := make(chan struct{}, 1)
	testLogger, _ := newDebuggingNullLogger(t)
	testLoggerEntry := testLogger.WithField("test", t.Name())

	tempDir := openTempDir(t)
	database := openDatabaseFixture(t)
	invoiceAbsFilePath, diAr := getDiResultFixture(t)

	for range 2 {
		_, insertErr := database.ExecContext(t.Context(), insertBmDocCategoryQuery, newBmDocUUID(), testVendorContoso, 1, 0, testInvoiceDate, testInvoiceDate, 1, 1, 0)
		require.NoError(t, insertErr)
	}
	rowCountsBefore := countBmDocRows(t, database)

	// when
	beleg, importErr := importIntoBelegManager(t.Context(), testLoggerEntry, database, dbSemaphore, tempDir, invoiceAbsFilePath, diAr.AnalyzeResult.Documents[0])

	// then
	require.ErrorContains(t, importErr, "exists more than once")
	assert.Nil(t, beleg)
	assert.Equal(t, rowCountsBefore, countBmDocRows(t, database), "transaction must be rolled back")
	dirEntries, readDirErr := os.ReadDir(tempDir.Name())
	require.NoError(t, readDirErr)
	assert.Empty(t, dirEntries, "copied file must be removed again")
}

func Test_gatherResultsFromProcessingFiles_boundedConcurrency(t *testing.T) {
	const concurrency = 2
	const fileCount = 6

	var inFlight, maxInFlight atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		current := inFlight.Add(1)
		defer inFlight.Add(-1)
		for {
			observedMax := maxInFlight.Load()
			if current <= observedMax || maxInFlight.CompareAndSwap(observedMax, current) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(server.Close)

	filesDir := t.TempDir()
	filesToImport := make([]string, fileCount)
	for i := range filesToImport {
		filesToImport[i] = filepath.Join(filesDir, fmt.Sprintf("invoice-%d.pdf", i))
		require.NoError(t, os.WriteFile(filesToImport[i], []byte("%PDF"), 0o600))
	}

	pdds := gatherResultsFromProcessingFiles(t.Context(), nil, newTestDIClient(server.URL), concurrency, openTempDir(t), filesToImport)

	require.Len(t, pdds, fileCount, "one result per file must be collected")
	for i, pdd := range pdds {
		assert.Equal(t, filesToImport[i], pdd.pathOfFileToImport, "results keep the order of the files")
		assert.Nil(t, pdd.beleg)
	}
	assert.EqualValues(t, concurrency, maxInFlight.Load(), "at most %d documents may be analyzed concurrently", concurrency)
}

func openTempDir(t *testing.T) *os.File {
	t.Helper()

	tempDir, openTempDirErr := os.Open(t.TempDir())
	require.NoError(t, openTempDirErr)
	t.Cleanup(func() {
		closeErr := tempDir.Close()
		require.NoError(t, closeErr)
	})

	return tempDir
}

func countBmDocRows(t *testing.T, db *sqlx.DB) map[string]int {
	t.Helper()

	counts := make(map[string]int)
	for _, table := range []string{"BmDoc_Asset", "BmDoc_Beleg", "BmDoc_Kategorie", "BmDoc_LinkTable"} {
		var count int
		require.NoError(t, db.GetContext(t.Context(), &count, "SELECT COUNT(*) FROM "+table))
		counts[table] = count
	}

	return counts
}

func assertBelegCreated(t *testing.T, logger *log.Entry, db *sqlx.DB, belegManagerDirectory *os.File, importedBeleg *bmDocBeleg, pathOfFileToImport string) *bmDocBeleg {
	t.Helper()

	repo := newRepository(db)
	bmDocAssets, fileInfoForAsset, findAssetErr := repo.findAssets(logger, belegManagerDirectory, pathOfFileToImport)
	require.NoError(t, findAssetErr)
	require.Len(t, bmDocAssets, 1)
	require.NotNil(t, fileInfoForAsset)

	docAsset := bmDocAssets[0]
	require.EqualValues(t, 1, docAsset.ID)
	assert.NotEmpty(t, docAsset.UUID)
	assert.Equal(t, invoiceExampleFileName, docAsset.Name)
	assert.EqualValues(t, 4, *docAsset.DocType)
	assert.EqualValues(t, 3, *docAsset.TargetDocType)
	assert.EqualValues(t, 0, *docAsset.OcrState)
	assert.Equal(t, invoiceExampleFileName, *docAsset.InternalPath)
	assert.EqualValues(t, 2, *docAsset.FileSyncState)
	assertDefaultBmDocEntity(t, docAsset.bmDocEntity)

	originalFileContent, readFileToImportErr := os.ReadFile(pathOfFileToImport)
	require.NoError(t, readFileToImportErr)
	finalBelegFile := filepath.Join(belegManagerDirectory.Name(), *docAsset.InternalPath)
	finalBelegFileContent, readFinalBelegFileErr := os.ReadFile(finalBelegFile)
	require.NoError(t, readFinalBelegFileErr)
	require.Len(t, originalFileContent, len(finalBelegFileContent), "The lengths of the files' contents should be equal")
	assert.Equal(t, originalFileContent, finalBelegFileContent, "The contents of the files should be equal")

	beleg, findBelegErr := repo.findBelegByID(logger, 1)
	require.NoError(t, findBelegErr)
	require.EqualValues(t, 1, beleg.ID)
	require.Equal(t, importedBeleg, beleg)
	assert.NotEmpty(t, beleg.UUID)
	assert.Equal(t, "MICROSOFT AND CONTONSO PARTNERSHIP PR... from CONTOSO to MICROSOFT", beleg.Name)
	assert.EqualValues(t, 3, *beleg.DocType)
	assert.Equal(t, "654123", *beleg.Number)
	assert.InEpsilon(t, 118368, *beleg.Amount, 0)
	assert.EqualValues(t, 0, *beleg.Netto)
	assert.InEpsilon(t, 20.0, *beleg.VAT, 0)
	assert.Equal(t, "- MICROSOFT AND CONTONSO PARTNERSHIP PROMOTION VIDEO PO 99881234"+prefixInvoiceTotalConfidence+"0.95", *beleg.Comment)
	assert.Equal(t, testInvoiceDate, *beleg.BelegDate)
	assertDefaultBmDocEntity(t, beleg.bmDocEntity)

	msCategory, findMsCategoryErr := repo.findCategoryByName(logger, testVendorMicrosoft)
	require.NoError(t, findMsCategoryErr)
	require.EqualValues(t, 11, msCategory.ID)
	assert.NotEmpty(t, msCategory.UUID)
	assert.Equal(t, testVendorMicrosoft, msCategory.Name)
	assert.EqualValues(t, 1, *msCategory.DocType)
	assertDefaultBmDocEntity(t, msCategory.bmDocEntity)

	ctsCategory, findCtsCategoryErr := repo.findCategoryByName(logger, testVendorContoso)
	require.NoError(t, findCtsCategoryErr)
	require.EqualValues(t, 12, ctsCategory.ID)
	assert.NotEmpty(t, ctsCategory.UUID)
	assert.Equal(t, testVendorContoso, ctsCategory.Name)
	assert.EqualValues(t, 1, *ctsCategory.DocType)
	assertDefaultBmDocEntity(t, ctsCategory.bmDocEntity)

	docLinks, findDocLinksErr := repo.findLinkByBelegAsTarget(logger, beleg)
	require.NoError(t, findDocLinksErr)
	require.Len(t, docLinks, 3)
	foundAssetLink := false
	foundMsLink := false
	foundCtsLink := false
	for _, link := range docLinks {
		switch link.SourceUUID {
		case docAsset.UUID:
			foundAssetLink = true
		case msCategory.UUID:
			foundMsLink = true
		case ctsCategory.UUID:
			foundCtsLink = true
		}
	}
	assert.True(t, foundAssetLink, "Asset link not found")
	assert.True(t, foundMsLink, "Microsoft category link not found")
	assert.True(t, foundCtsLink, "Contoso category link not found")

	return beleg
}

func assertBelegUpdate(t *testing.T, logger *log.Entry, db *sqlx.DB, belegBefore, reimportedBeleg *bmDocBeleg) {
	t.Helper()

	repo := newRepository(db)
	beleg, findBelegErr := repo.findBelegByID(logger, 1)
	require.NoError(t, findBelegErr)
	require.EqualValues(t, 1, beleg.ID)
	require.Equal(t, reimportedBeleg, beleg)
	assertDefaultBmDocEntity(t, beleg.bmDocEntity)
	assert.NotEqual(t, belegBefore.DocDate, beleg.DocDate)
}

func assertDefaultBmDocEntity(t *testing.T, e bmDocEntity) {
	t.Helper()

	assert.EqualValues(t, 0, *e.DeleteState)
	assert.NotEmpty(t, *e.DocDate)
	assert.NotEmpty(t, *e.TimestampCreated)
	assert.Nil(t, e.Unread)
	assert.EqualValues(t, 1, *e.Sync)
	assert.EqualValues(t, 1, *e.NeedUpSync)
	assert.EqualValues(t, 0, *e.NeedDownSync)
	assert.Nil(t, e.TimestampLastSync)
}

func openDatabaseFixture(t *testing.T) *sqlx.DB {
	t.Helper()

	copiedDBPath := copyDatabaseFixture(t, t.TempDir())
	sqliteDB, openErr := sqlx.Open("sqlite", "file:"+copiedDBPath)
	require.NoError(t, openErr)
	t.Cleanup(func() {
		dbCloseErr := sqliteDB.Close()
		assert.NoError(t, dbCloseErr)
	})

	return sqliteDB
}

func getDiResultFixture(t *testing.T) (string, *diAnalysisStatus) {
	t.Helper()

	resultFilePath := filepath.Join(testDataDirectoryName, documentAnalysisExampleResultFileName)
	file, readErr := os.ReadFile(resultFilePath)
	require.NoError(t, readErr)

	var diAr diAnalysisStatus
	unmarshalErr := json.Unmarshal(file, &diAr)
	require.NoError(t, unmarshalErr)

	invoiceFilePath := filepath.Join(testDataDirectoryName, invoiceExampleFileName)
	return invoiceFilePath, &diAr
}
