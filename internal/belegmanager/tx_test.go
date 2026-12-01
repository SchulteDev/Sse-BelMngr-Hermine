package belegmanager

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager/bmtest"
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

	return bmtest.WriteFile(t, t.TempDir(), testFileName, content)
}

// importInTx imports filePath with data like the importer does (linked to the unassigned asset FindImported returns)
// and links the customer and vendor categories in one transaction.
func importInTx(t *testing.T, store *Store, filePath string, data BelegData) (*Beleg, error) {
	t.Helper()

	_, unassigned, findErr := store.FindImported(t.Context(), filePath)
	require.NoError(t, findErr)
	tx, beginErr := store.Begin(t.Context())
	require.NoError(t, beginErr)
	defer func() { assert.NoError(t, tx.Rollback()) }()

	beleg, err := tx.CreateBeleg(t.Context(), filePath, data, unassigned)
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

func TestTx_CreateBeleg(t *testing.T) {
	dataDir := t.TempDir()
	bmtest.CopyEmptyDatabase(t, dataDir)
	store := openStore(t, dataDir)
	filePath := writeFileToImport(t, "invoice content")

	importedBeleg, importErr := importInTx(t, store, filePath, testBelegData())

	require.NoError(t, importErr)
	assertBelegCreated(t, store, importedBeleg, filePath)
}

func TestTx_sameNameAndSizeButDifferentContentCreatesNewBeleg(t *testing.T) {
	dataDir := t.TempDir()
	bmtest.CopyEmptyDatabase(t, dataDir)
	store := openStore(t, dataDir)
	store.now = func() time.Time { return time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC) }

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
	bmtest.CopyEmptyDatabase(t, dataDir)
	store := openStore(t, dataDir)
	filePath := writeFileToImport(t, "invoice content")

	for range 2 {
		_, insertErr := store.db.ExecContext(t.Context(), insertBmDocCategoryQuery, newBmDocUUID(), testVendorContoso, 1, 0, testInvoiceDate, testInvoiceDate, 1, 1, 0)
		require.NoError(t, insertErr)
	}
	tablesBefore := bmtest.DumpBmDocTables(t, store.db)

	// when
	beleg, importErr := importInTx(t, store, filePath, testBelegData())

	// then
	require.ErrorContains(t, importErr, "exists more than once")
	assert.Nil(t, beleg)
	assert.Equal(t, tablesBefore, bmtest.DumpBmDocTables(t, store.db), "transaction must be rolled back")
	assert.NoFileExists(t, filepath.Join(dataDir, testFileName), "copied file must be removed again")
}

func TestTx_rollbackAfterCommitKeepsFile(t *testing.T) {
	dataDir := t.TempDir()
	bmtest.CopyEmptyDatabase(t, dataDir)
	store := openStore(t, dataDir)

	tx, beginErr := store.Begin(t.Context())
	require.NoError(t, beginErr)
	_, createErr := tx.CreateBeleg(t.Context(), writeFileToImport(t, "invoice content"), testBelegData(), nil)
	require.NoError(t, createErr)
	require.NoError(t, tx.Commit())

	require.NoError(t, tx.Rollback())
	assert.FileExists(t, filepath.Join(dataDir, testFileName))
}

func assertBelegCreated(t *testing.T, store *Store, importedBeleg *Beleg, pathOfFileToImport string) {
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

	beleg, findBelegErr := repo.findBelegByAsset(t.Context(), docAsset)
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

func Test_hashFile(t *testing.T) {
	filePath := writeFileToImport(t, "abc")

	hash, size, err := hashFile(os.Open(filePath))
	require.NoError(t, err)
	assert.Equal(t, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad", hex.EncodeToString(hash))
	assert.EqualValues(t, 3, size)

	_, _, err = hashFile(os.Open(filepath.Join(t.TempDir(), "missing")))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestTx_reimportOfUnassignedAssetCreatesBelegForIt(t *testing.T) {
	dataDir := t.TempDir()
	bmtest.CopyEmptyDatabase(t, dataDir)
	store := openStore(t, dataDir)
	assetUUID := insertUnassignedAsset(t, store, testFileName)

	// when
	beleg, importErr := importInTx(t, store, writeFileToImport(t, "invoice content"), testBelegData())

	// then a Beleg is created and linked to the existing asset, the file is not copied again
	require.NoError(t, importErr)
	assert.Contains(t, sourceUUIDs(linksToBeleg(t, store, beleg)), assetUUID)
	assert.Len(t, bmtest.DumpBmDocTables(t, store.db)["BmDoc_Asset"], 1)
	assert.ElementsMatch(t, []string{DatabaseFileName, testFileName}, bmtest.DataDirFiles(t, dataDir))
}

// insertUnassignedAsset stores "invoice content" as internalPath in the data directory and inserts a BmDoc_Asset
// for it without a Beleg, as BelegManager holds a document not assigned yet. It returns the asset's UUID.
func insertUnassignedAsset(t *testing.T, store *Store, internalPath string) string {
	t.Helper()

	bmtest.WriteFile(t, store.DataDir(), internalPath, "invoice content")
	assetUUID := newBmDocUUID()
	_, insertErr := store.db.ExecContext(t.Context(), insertBmDocAssetQuery,
		assetUUID, testFileName, 4, 0, testInvoiceDate, testInvoiceDate, 1, 1, 0, 3, 0, internalPath, 2)
	require.NoError(t, insertErr)

	return assetUUID
}

func sourceUUIDs(links []Link) []string {
	uuids := make([]string, 0, len(links))
	for _, link := range links {
		uuids = append(uuids, link.SourceUUID)
	}

	return uuids
}

func TestStore_FindImported(t *testing.T) {
	newStore := func(t *testing.T) *Store {
		t.Helper()
		dataDir := t.TempDir()
		bmtest.CopyEmptyDatabase(t, dataDir)

		return openStore(t, dataDir)
	}
	setUp := func(t *testing.T) (*Store, *Beleg) {
		t.Helper()
		store := newStore(t)
		beleg, importErr := importInTx(t, store, writeFileToImport(t, "invoice content"), testBelegData())
		require.NoError(t, importErr)

		return store, beleg
	}
	notFound := func(t *testing.T, store *Store, content string) {
		t.Helper()
		found, unassigned, err := store.FindImported(t.Context(), writeFileToImport(t, content))
		require.NoError(t, err)
		assert.Nil(t, found)
		assert.Nil(t, unassigned)
	}

	t.Run("imported unchanged", func(t *testing.T) {
		store, importedBeleg := setUp(t)

		// The same content in a file of the same name elsewhere counts as the same file.
		found, unassigned, err := store.FindImported(t.Context(), writeFileToImport(t, "invoice content"))

		require.NoError(t, err)
		assert.Equal(t, importedBeleg, found)
		assert.Nil(t, unassigned)
	})

	t.Run("Beleg deleted in BelegManager", func(t *testing.T) {
		store, importedBeleg := setUp(t)
		_, execErr := store.db.ExecContext(t.Context(), "UPDATE BmDoc_Beleg SET deleteState = 1")
		require.NoError(t, execErr)

		found, _, err := store.FindImported(t.Context(), writeFileToImport(t, "invoice content"))

		require.NoError(t, err)
		require.NotNil(t, found, "a deleted Beleg must not be created again")
		assert.Equal(t, importedBeleg.ID, found.ID)
		assert.True(t, found.IsDeleted())
	})

	t.Run("copy stored with time suffix", func(t *testing.T) {
		store, _ := setUp(t)
		// Same name, different content: stored with a time suffix and found by its internalPath.
		otherFile := writeFileToImport(t, "other invoice")
		otherBeleg, importErr := importInTx(t, store, otherFile, testBelegData())
		require.NoError(t, importErr)

		found, _, err := store.FindImported(t.Context(), otherFile)

		require.NoError(t, err)
		require.NotNil(t, found)
		assert.Equal(t, otherBeleg.ID, found.ID)
	})

	t.Run("same name and size, different content", func(t *testing.T) {
		store, _ := setUp(t)

		notFound(t, store, "INVOICE content")
	})

	t.Run("asset deleted", func(t *testing.T) {
		store, _ := setUp(t)
		_, execErr := store.db.ExecContext(t.Context(), "UPDATE BmDoc_Asset SET deleteState = 1")
		require.NoError(t, execErr)

		notFound(t, store, "invoice content")
	})

	t.Run("not imported", func(t *testing.T) {
		notFound(t, newStore(t), "invoice content")
	})

	t.Run("stored file missing", func(t *testing.T) {
		store, _ := setUp(t)
		require.NoError(t, os.Remove(filepath.Join(store.DataDir(), testFileName)))

		notFound(t, store, "invoice content")
	})

	t.Run("assets without Beleg", func(t *testing.T) {
		store := newStore(t)
		olderUUID := insertUnassignedAsset(t, store, testFileName)
		insertUnassignedAsset(t, store, "newer-copy.pdf")

		found, unassigned, err := store.FindImported(t.Context(), writeFileToImport(t, "invoice content"))

		require.NoError(t, err)
		assert.Nil(t, found, "an unassigned asset still needs an analysis to get a Beleg")
		require.NotNil(t, unassigned)
		assert.Equal(t, olderUUID, unassigned.UUID, "the oldest one")
	})

	t.Run("older asset unassigned, newer asset linked", func(t *testing.T) {
		store, importedBeleg := setUp(t)
		newerUUID := insertUnassignedAsset(t, store, "newer-copy.pdf")
		// Move the link of the Beleg from the older asset to the newer one.
		_, linkErr := store.db.ExecContext(t.Context(), "UPDATE BmDoc_LinkTable SET sourceUuid = ? WHERE targetUuid = ? AND sourceUuid IN (SELECT uuid FROM BmDoc_Asset)", newerUUID, importedBeleg.UUID)
		require.NoError(t, linkErr)

		found, unassigned, err := store.FindImported(t.Context(), writeFileToImport(t, "invoice content"))

		require.NoError(t, err)
		require.NotNil(t, found, "the Beleg of any asset with the same content counts")
		assert.Equal(t, importedBeleg.ID, found.ID)
		assert.Nil(t, unassigned)
	})

	t.Run("linked Beleg missing", func(t *testing.T) {
		store, _ := setUp(t)
		_, execErr := store.db.ExecContext(t.Context(), "DELETE FROM BmDoc_Beleg")
		require.NoError(t, execErr)
		filePath := writeFileToImport(t, "invoice content")

		found, unassigned, err := store.FindImported(t.Context(), filePath)

		require.NoError(t, err, "a dangling link must not fail the file on every run")
		assert.Nil(t, found)
		require.NotNil(t, unassigned)
		reimported, importErr := importInTx(t, store, filePath, testBelegData())
		require.NoError(t, importErr)
		found, _, err = store.FindImported(t.Context(), filePath)
		require.NoError(t, err)
		require.NotNil(t, found)
		assert.Equal(t, reimported.ID, found.ID, "imported again, then skipped")
	})

	t.Run("file to import missing", func(t *testing.T) {
		store, _ := setUp(t)

		_, _, err := store.FindImported(t.Context(), filepath.Join(t.TempDir(), testFileName))

		require.ErrorIs(t, err, os.ErrNotExist)
		require.ErrorContains(t, err, "failed to hash file to import")
	})
}

// linksToBeleg returns the links to beleg, e.g. from its asset and its categories.
func linksToBeleg(t *testing.T, store *Store, beleg *Beleg) []Link {
	t.Helper()

	var links []Link
	require.NoError(t, store.db.SelectContext(t.Context(), &links, "SELECT * FROM BmDoc_LinkTable WHERE targetUuid = ?", beleg.UUID))

	return links
}

// TestTx_CreateBeleg_assetLinkedSinceLookup covers two identical files in one run: both look up the same
// unassigned asset before either is imported, so the second one must not link a second Beleg to it.
func TestTx_CreateBeleg_assetLinkedSinceLookup(t *testing.T) {
	dataDir := t.TempDir()
	bmtest.CopyEmptyDatabase(t, dataDir)
	store := openStore(t, dataDir)
	unassignedUUID := insertUnassignedAsset(t, store, testFileName)
	firstFile := writeFileToImport(t, "invoice content")
	_, unassigned, findErr := store.FindImported(t.Context(), firstFile)
	require.NoError(t, findErr)
	require.NotNil(t, unassigned)

	files := []string{firstFile, writeFileToImport(t, "invoice content")}
	sources := make([]string, 0, len(files))
	for _, filePath := range files {
		tx, beginErr := store.Begin(t.Context())
		require.NoError(t, beginErr)
		beleg, createErr := tx.CreateBeleg(t.Context(), filePath, testBelegData(), unassigned)
		require.NoError(t, createErr)
		require.NoError(t, tx.Commit())
		links := linksToBeleg(t, store, beleg)
		require.Len(t, links, 1)
		sources = append(sources, links[0].SourceUUID)
	}

	assert.Equal(t, unassignedUUID, sources[0])
	assert.NotEqual(t, unassignedUUID, sources[1], "the second file gets its own asset")
}
