package belegmanager

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testFileName        = "Azure DI example english invoice.png"
	testVendorMicrosoft = "MICROSOFT"
	testVendorContoso   = "CONTOSO"
	testInvoiceDate     = "2023-01-15"
	testBelegName       = "MICROSOFT AND CONTONSO PARTNERSHIP PR... from CONTOSO to MICROSOFT"
	testBelegComment    = "- MICROSOFT AND CONTONSO PARTNERSHIP PROMOTION VIDEO PO 99881234\n\nInvoiceTotal confidence: 0.95"
)

func testBelegData() BelegData {
	return BelegData{
		Name:    testBelegName,
		Number:  "654123",
		Date:    new(testInvoiceDate),
		Amount:  new(118368.0),
		VAT:     new(20.0),
		Comment: testBelegComment,
	}
}

// writeFileToImport writes a file to import into a new temporary directory and returns its path.
func writeFileToImport(t *testing.T, content string) string {
	t.Helper()

	filePath := filepath.Join(t.TempDir(), testFileName)
	require.NoError(t, os.WriteFile(filePath, []byte(content), 0o600))

	return filePath
}

// importInTx imports filePath with data and links the customer and vendor categories in one transaction.
func importInTx(t *testing.T, store *Store, filePath string, data BelegData) (*Beleg, error) {
	t.Helper()

	tx, beginErr := store.Begin(t.Context())
	require.NoError(t, beginErr)
	defer func() { assert.NoError(t, tx.Rollback()) }()

	beleg, err := tx.CreateOrUpdateBeleg(t.Context(), filePath, data)
	if err != nil {
		return nil, err
	}
	if err := tx.LinkCategory(t.Context(), testVendorMicrosoft, beleg); err != nil {
		return nil, err
	}
	if err := tx.LinkCategory(t.Context(), testVendorContoso, beleg); err != nil {
		return nil, err
	}

	return beleg, tx.Commit()
}

func TestTx_createAndUpdateBeleg(t *testing.T) {
	// given
	dataDir := t.TempDir()
	copyDatabaseFixture(t, dataDir)
	store := openStore(t, dataDir)
	store.now = fakeClock(time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC), time.Second)
	filePath := writeFileToImport(t, "invoice content")

	// when
	importedBeleg, importErrInsert := importInTx(t, store, filePath, testBelegData())
	require.NoError(t, importErrInsert)

	// then
	createdBeleg := assertBelegCreated(t, store, importedBeleg, filePath)

	// when
	updatedData := testBelegData()
	updatedData.Comment = "updated"
	// The same content in a file of the same name elsewhere counts as the same file.
	reimportedBeleg, importErrUpdate := importInTx(t, store, writeFileToImport(t, "invoice content"), updatedData)
	require.NoError(t, importErrUpdate)

	// then
	assertBelegUpdate(t, store, createdBeleg, reimportedBeleg)
	assert.Equal(t, "updated", *reimportedBeleg.Comment)
	entries, readDirErr := os.ReadDir(dataDir)
	require.NoError(t, readDirErr)
	assert.Len(t, entries, 2, "the file must not be copied again, only the database and the copy exist")
}

func TestTx_sameNameAndSizeButDifferentContentCreatesNewBeleg(t *testing.T) {
	dataDir := t.TempDir()
	copyDatabaseFixture(t, dataDir)
	store := openStore(t, dataDir)
	store.now = fakeClock(time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC), time.Second)

	firstBeleg, firstErr := importInTx(t, store, writeFileToImport(t, "first invoice"), testBelegData())
	require.NoError(t, firstErr)
	// Same name and size, different content.
	secondBeleg, secondErr := importInTx(t, store, writeFileToImport(t, "other invoice"), testBelegData())
	require.NoError(t, secondErr)

	assert.NotEqual(t, firstBeleg.ID, secondBeleg.ID)
	copies, globErr := filepath.Glob(filepath.Join(dataDir, "Azure DI example english invoice_20261201*.png"))
	require.NoError(t, globErr)
	assert.Len(t, copies, 1, "the second file must be copied with a time suffix")
}

// TestTx_rollbackOnError forces an error after the BmDoc_Asset, BmDoc_Beleg, the customer's BmDoc_Kategorie
// and the links have been inserted: the vendor's category name exists twice.
func TestTx_rollbackOnError(t *testing.T) {
	// given
	dataDir := t.TempDir()
	copyDatabaseFixture(t, dataDir)
	store := openStore(t, dataDir)
	filePath := writeFileToImport(t, "invoice content")

	for range 2 {
		_, insertErr := store.db.ExecContext(t.Context(), insertBmDocCategoryQuery, newBmDocUUID(), testVendorContoso, 1, 0, testInvoiceDate, testInvoiceDate, 1, 1, 0)
		require.NoError(t, insertErr)
	}
	rowCountsBefore := countBmDocRows(t, store)

	// when
	beleg, importErr := importInTx(t, store, filePath, testBelegData())

	// then
	require.ErrorContains(t, importErr, "exists more than once")
	assert.Nil(t, beleg)
	assert.Equal(t, rowCountsBefore, countBmDocRows(t, store), "transaction must be rolled back")
	assert.NoFileExists(t, filepath.Join(dataDir, testFileName), "copied file must be removed again")
}

func TestTx_rollbackAfterCommitKeepsFile(t *testing.T) {
	dataDir := t.TempDir()
	copyDatabaseFixture(t, dataDir)
	store := openStore(t, dataDir)

	tx, beginErr := store.Begin(t.Context())
	require.NoError(t, beginErr)
	_, createErr := tx.CreateOrUpdateBeleg(t.Context(), writeFileToImport(t, "invoice content"), testBelegData())
	require.NoError(t, createErr)
	require.NoError(t, tx.Commit())

	require.NoError(t, tx.Rollback())
	assert.FileExists(t, filepath.Join(dataDir, testFileName))
}

func countBmDocRows(t *testing.T, store *Store) map[string]int {
	t.Helper()

	counts := make(map[string]int)
	for _, table := range []string{"BmDoc_Asset", "BmDoc_Beleg", "BmDoc_Kategorie", "BmDoc_LinkTable"} {
		var count int
		require.NoError(t, store.db.GetContext(t.Context(), &count, "SELECT COUNT(*) FROM "+table))
		counts[table] = count
	}

	return counts
}

func assertBelegCreated(t *testing.T, store *Store, importedBeleg *Beleg, pathOfFileToImport string) *Beleg {
	t.Helper()

	repo := newRepository(store.db, store.now)
	bmDocAssets, findAssetErr := repo.findAssetsByFileName(t.Context(), filepath.Base(pathOfFileToImport))
	require.NoError(t, findAssetErr)
	require.Len(t, bmDocAssets, 1)

	docAsset := bmDocAssets[0]
	require.EqualValues(t, 1, docAsset.ID)
	assert.NotEmpty(t, docAsset.UUID)
	assert.Equal(t, testFileName, docAsset.Name)
	assert.EqualValues(t, 4, *docAsset.DocType)
	assert.EqualValues(t, 3, *docAsset.TargetDocType)
	assert.EqualValues(t, 0, *docAsset.OcrState)
	assert.Equal(t, testFileName, *docAsset.InternalPath)
	assert.EqualValues(t, 2, *docAsset.FileSyncState)
	assertDefaultEntity(t, docAsset.Entity)

	originalFileContent, readFileToImportErr := os.ReadFile(pathOfFileToImport)
	require.NoError(t, readFileToImportErr)
	finalBelegFileContent, readFinalBelegFileErr := os.ReadFile(filepath.Join(store.DataDir(), *docAsset.InternalPath))
	require.NoError(t, readFinalBelegFileErr)
	assert.Equal(t, originalFileContent, finalBelegFileContent, "The contents of the files should be equal")

	beleg, findBelegErr := repo.findBelegByID(t.Context(), 1)
	require.NoError(t, findBelegErr)
	require.EqualValues(t, 1, beleg.ID)
	require.Equal(t, importedBeleg, beleg)
	assert.NotEmpty(t, beleg.UUID)
	assert.Equal(t, testBelegName, beleg.Name)
	assert.EqualValues(t, 3, *beleg.DocType)
	assert.Equal(t, "654123", *beleg.Number)
	assert.InEpsilon(t, 118368, *beleg.Amount, 0)
	assert.EqualValues(t, 0, *beleg.Netto)
	assert.InEpsilon(t, 20.0, *beleg.VAT, 0)
	assert.Equal(t, testBelegComment, *beleg.Comment)
	assert.Equal(t, testInvoiceDate, *beleg.BelegDate)
	assertDefaultEntity(t, beleg.Entity)

	msCategory, findMsCategoryErr := repo.findCategoryByName(t.Context(), testVendorMicrosoft)
	require.NoError(t, findMsCategoryErr)
	require.EqualValues(t, 11, msCategory.ID)
	assert.NotEmpty(t, msCategory.UUID)
	assert.Equal(t, testVendorMicrosoft, msCategory.Name)
	assert.EqualValues(t, 1, *msCategory.DocType)
	assertDefaultEntity(t, msCategory.Entity)

	ctsCategory, findCtsCategoryErr := repo.findCategoryByName(t.Context(), testVendorContoso)
	require.NoError(t, findCtsCategoryErr)
	require.EqualValues(t, 12, ctsCategory.ID)
	assert.NotEmpty(t, ctsCategory.UUID)
	assert.Equal(t, testVendorContoso, ctsCategory.Name)
	assert.EqualValues(t, 1, *ctsCategory.DocType)
	assertDefaultEntity(t, ctsCategory.Entity)

	docLinks := linksToBeleg(t, store, beleg)
	sources := make([]string, 0, len(docLinks))
	for _, link := range docLinks {
		sources = append(sources, link.SourceUUID)
	}
	assert.ElementsMatch(t, []string{docAsset.UUID, msCategory.UUID, ctsCategory.UUID}, sources)

	return beleg
}

func assertBelegUpdate(t *testing.T, store *Store, belegBefore, reimportedBeleg *Beleg) {
	t.Helper()

	beleg, findBelegErr := newRepository(store.db, store.now).findBelegByID(t.Context(), 1)
	require.NoError(t, findBelegErr)
	require.EqualValues(t, 1, beleg.ID)
	require.Equal(t, reimportedBeleg, beleg)
	assertDefaultEntity(t, beleg.Entity)
	assert.NotEqual(t, belegBefore.DocDate, beleg.DocDate)
}

func assertDefaultEntity(t *testing.T, e Entity) {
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

func TestTx_deletedAssetCreatesNewBeleg(t *testing.T) {
	dataDir := t.TempDir()
	copyDatabaseFixture(t, dataDir)
	store := openStore(t, dataDir)
	filePath := writeFileToImport(t, "invoice content")

	firstBeleg, firstErr := importInTx(t, store, filePath, testBelegData())
	require.NoError(t, firstErr)
	_, execErr := store.db.ExecContext(t.Context(), "UPDATE BmDoc_Asset SET deleteState = 1")
	require.NoError(t, execErr)
	secondBeleg, secondErr := importInTx(t, store, filePath, testBelegData())
	require.NoError(t, secondErr)

	assert.NotEqual(t, firstBeleg.ID, secondBeleg.ID)
}

func Test_hashFile(t *testing.T) {
	filePath := writeFileToImport(t, "abc")

	hash, err := hashFile(os.Open(filePath))
	require.NoError(t, err)
	assert.Equal(t, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad", hex.EncodeToString(hash))

	_, err = hashFile(os.Open(filepath.Join(t.TempDir(), "missing")))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestTx_reimportOfCopyWithTimeSuffixUpdatesItsBeleg(t *testing.T) {
	dataDir := t.TempDir()
	copyDatabaseFixture(t, dataDir)
	store := openStore(t, dataDir)
	store.now = fakeClock(time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC), time.Second)

	_, firstErr := importInTx(t, store, writeFileToImport(t, "first invoice"), testBelegData())
	require.NoError(t, firstErr)
	// Same name, different content: stored with a time suffix.
	secondFile := writeFileToImport(t, "other invoice")
	secondBeleg, secondErr := importInTx(t, store, secondFile, testBelegData())
	require.NoError(t, secondErr)
	rowCountsBefore := countBmDocRows(t, store)

	// when the second file is imported again
	updatedData := testBelegData()
	updatedData.Comment = "updated"
	reimportedBeleg, reimportErr := importInTx(t, store, secondFile, updatedData)

	// then its Beleg is updated, nothing new is created
	require.NoError(t, reimportErr)
	assert.Equal(t, secondBeleg.ID, reimportedBeleg.ID)
	assert.Equal(t, "updated", *reimportedBeleg.Comment)
	assert.Equal(t, rowCountsBefore, countBmDocRows(t, store))
	entries, readDirErr := os.ReadDir(dataDir)
	require.NoError(t, readDirErr)
	assert.Len(t, entries, 3, "database and the two copies only")
}

func TestTx_reimportOfUnassignedAssetCreatesBelegForIt(t *testing.T) {
	dataDir := t.TempDir()
	copyDatabaseFixture(t, dataDir)
	store := openStore(t, dataDir)
	// An asset BelegManager holds without a Beleg, with its file in the data directory.
	require.NoError(t, os.WriteFile(filepath.Join(dataDir, testFileName), []byte("invoice content"), 0o600))
	assetUUID := newBmDocUUID()
	_, insertErr := store.db.ExecContext(t.Context(), insertBmDocAssetQuery, assetUUID, testFileName, 4, 0, testInvoiceDate, testInvoiceDate, 1, 1, 0, 3, 0, testFileName, 2)
	require.NoError(t, insertErr)

	// when
	beleg, importErr := importInTx(t, store, writeFileToImport(t, "invoice content"), testBelegData())

	// then a Beleg is created and linked to the existing asset, the file is not copied again
	require.NoError(t, importErr)
	repo := newRepository(store.db, store.now)
	assert.Contains(t, sourceUUIDs(linksToBeleg(t, store, beleg)), assetUUID)
	assets, assetsErr := repo.findAssetsByFileName(t.Context(), testFileName)
	require.NoError(t, assetsErr)
	assert.Len(t, assets, 1)
	entries, readDirErr := os.ReadDir(dataDir)
	require.NoError(t, readDirErr)
	assert.Len(t, entries, 2, "database and the existing file only")
}

func sourceUUIDs(links []Link) []string {
	uuids := make([]string, 0, len(links))
	for _, link := range links {
		uuids = append(uuids, link.SourceUUID)
	}

	return uuids
}

func TestStore_FindImportedBeleg(t *testing.T) {
	setUp := func(t *testing.T) (*Store, *Beleg) {
		t.Helper()
		dataDir := t.TempDir()
		copyDatabaseFixture(t, dataDir)
		store := openStore(t, dataDir)
		beleg, importErr := importInTx(t, store, writeFileToImport(t, "invoice content"), testBelegData())
		require.NoError(t, importErr)

		return store, beleg
	}

	t.Run("imported unchanged", func(t *testing.T) {
		store, importedBeleg := setUp(t)

		// The same content in a file of the same name elsewhere counts as the same file.
		found, err := store.FindImportedBeleg(t.Context(), writeFileToImport(t, "invoice content"))

		require.NoError(t, err)
		assert.Equal(t, importedBeleg, found)
	})

	t.Run("Beleg deleted in BelegManager", func(t *testing.T) {
		store, importedBeleg := setUp(t)
		_, execErr := store.db.ExecContext(t.Context(), "UPDATE BmDoc_Beleg SET deleteState = 1")
		require.NoError(t, execErr)

		found, err := store.FindImportedBeleg(t.Context(), writeFileToImport(t, "invoice content"))

		require.NoError(t, err)
		require.NotNil(t, found, "a deleted Beleg must not be created again")
		assert.Equal(t, importedBeleg.ID, found.ID)
		assert.True(t, found.IsDeleted())
	})

	t.Run("same name and size, different content", func(t *testing.T) {
		store, _ := setUp(t)

		found, err := store.FindImportedBeleg(t.Context(), writeFileToImport(t, "INVOICE content"))

		require.NoError(t, err)
		assert.Nil(t, found)
	})

	t.Run("asset deleted", func(t *testing.T) {
		store, _ := setUp(t)
		_, execErr := store.db.ExecContext(t.Context(), "UPDATE BmDoc_Asset SET deleteState = 1")
		require.NoError(t, execErr)

		found, err := store.FindImportedBeleg(t.Context(), writeFileToImport(t, "invoice content"))

		require.NoError(t, err)
		assert.Nil(t, found)
	})

	t.Run("not imported", func(t *testing.T) {
		dataDir := t.TempDir()
		copyDatabaseFixture(t, dataDir)
		store := openStore(t, dataDir)

		found, err := store.FindImportedBeleg(t.Context(), writeFileToImport(t, "invoice content"))

		require.NoError(t, err)
		assert.Nil(t, found)
	})

	t.Run("asset without Beleg", func(t *testing.T) {
		dataDir := t.TempDir()
		copyDatabaseFixture(t, dataDir)
		store := openStore(t, dataDir)
		require.NoError(t, os.WriteFile(filepath.Join(dataDir, testFileName), []byte("invoice content"), 0o600))
		_, insertErr := store.db.ExecContext(t.Context(), insertBmDocAssetQuery, newBmDocUUID(), testFileName, 4, 0, testInvoiceDate, testInvoiceDate, 1, 1, 0, 3, 0, testFileName, 2)
		require.NoError(t, insertErr)

		found, err := store.FindImportedBeleg(t.Context(), writeFileToImport(t, "invoice content"))

		require.NoError(t, err)
		assert.Nil(t, found, "an unassigned asset still needs an analysis to get a Beleg")
	})

	t.Run("older asset unassigned, newer asset linked", func(t *testing.T) {
		store, importedBeleg := setUp(t)
		const newerInternalPath = "newer-copy.pdf"
		require.NoError(t, os.WriteFile(filepath.Join(store.DataDir(), newerInternalPath), []byte("invoice content"), 0o600))
		newerUUID := newBmDocUUID()
		_, insertErr := store.db.ExecContext(t.Context(), insertBmDocAssetQuery, newerUUID, testFileName, 4, 0, testInvoiceDate, testInvoiceDate, 1, 1, 0, 3, 0, newerInternalPath, 2)
		require.NoError(t, insertErr)
		// Move the link of the Beleg from the older asset to the newer one.
		_, linkErr := store.db.ExecContext(t.Context(), "UPDATE BmDoc_LinkTable SET sourceUuid = ? WHERE targetUuid = ? AND sourceUuid IN (SELECT uuid FROM BmDoc_Asset)", newerUUID, importedBeleg.UUID)
		require.NoError(t, linkErr)

		found, err := store.FindImportedBeleg(t.Context(), writeFileToImport(t, "invoice content"))

		require.NoError(t, err)
		require.NotNil(t, found, "the Beleg of any asset with the same content counts")
		assert.Equal(t, importedBeleg.ID, found.ID)
	})

	t.Run("file to import missing", func(t *testing.T) {
		store, _ := setUp(t)

		_, err := store.FindImportedBeleg(t.Context(), filepath.Join(t.TempDir(), testFileName))

		require.ErrorIs(t, err, os.ErrNotExist)
	})
}

// linksToBeleg returns the links to beleg, e.g. from its asset and its categories.
func linksToBeleg(t *testing.T, store *Store, beleg *Beleg) []Link {
	t.Helper()

	var links []Link
	require.NoError(t, store.db.SelectContext(t.Context(), &links, "SELECT * FROM BmDoc_LinkTable WHERE targetUuid = ?", beleg.UUID))

	return links
}
