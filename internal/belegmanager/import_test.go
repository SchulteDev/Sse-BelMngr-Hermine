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
		Name:       testBelegName,
		Number:     "654123",
		Date:       new(testInvoiceDate),
		Amount:     new(118368.0),
		VAT:        new(20.0),
		Comment:    testBelegComment,
		Categories: []string{testVendorMicrosoft, testVendorContoso},
	}
}

func writeFileToImport(t *testing.T, content string) string {
	t.Helper()

	return bmtest.WriteFile(t, t.TempDir(), testFileName, content)
}

func TestStore_Import(t *testing.T) {
	dataDir := t.TempDir()
	bmtest.CopyEmptyDatabase(t, dataDir)
	store := openStore(t, dataDir)
	filePath := writeFileToImport(t, "invoice content")

	importedBeleg, importErr := store.Import(t.Context(), filePath, testBelegData())

	require.NoError(t, importErr)
	assertBelegCreated(t, store, importedBeleg, filePath)
}

func TestStore_Import_sameNameAndSizeButDifferentContentCreatesNewBeleg(t *testing.T) {
	dataDir := t.TempDir()
	bmtest.CopyEmptyDatabase(t, dataDir)
	store := openStore(t, dataDir)
	store.now = func() time.Time { return time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC) }

	firstBeleg, firstErr := store.Import(t.Context(), writeFileToImport(t, "first invoice"), testBelegData())
	require.NoError(t, firstErr)
	categories := bmtest.DumpBmDocTables(t, store.db)["BmDoc_Kategorie"]
	// Same name and size, different content.
	secondBeleg, secondErr := store.Import(t.Context(), writeFileToImport(t, "other invoice"), testBelegData())
	require.NoError(t, secondErr)

	assert.NotEqual(t, firstBeleg.ID, secondBeleg.ID)
	assert.Equal(t, categories, bmtest.DumpBmDocTables(t, store.db)["BmDoc_Kategorie"], "the categories are reused")
	assert.Len(t, linksToBeleg(t, store, secondBeleg), 3, "linked to its asset and both categories")
	copies, globErr := filepath.Glob(filepath.Join(dataDir, "Azure DI example english invoice_20261201*.png"))
	require.NoError(t, globErr)
	assert.Len(t, copies, 1, "the second file must be copied with a time suffix")
}

// TestStore_Import_rollbackOnError fails at the last category, after all other inserts.
func TestStore_Import_rollbackOnError(t *testing.T) {
	tests := []struct {
		name          string
		deleteStates  []int
		wantErrSuffix string
	}{
		{name: "category exists twice", deleteStates: []int{0, 0}, wantErrSuffix: "exists more than once, check in BelegManager"},
		{name: "category deleted", deleteStates: []int{1}, wantErrSuffix: "is deleted, check in BelegManager"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dataDir := t.TempDir()
			bmtest.CopyEmptyDatabase(t, dataDir)
			store := openStore(t, dataDir)
			filePath := writeFileToImport(t, "invoice content")
			for _, deleteState := range tt.deleteStates {
				_, insertErr := store.db.ExecContext(t.Context(), insertBmDocCategoryQuery,
					newBmDocUUID(), testVendorContoso, 1, deleteState, testInvoiceDate, testInvoiceDate, 1, 1, 0)
				require.NoError(t, insertErr)
			}
			tablesBefore := bmtest.DumpBmDocTables(t, store.db)

			beleg, importErr := store.Import(t.Context(), filePath, testBelegData())

			require.ErrorContains(t, importErr, `failed to link category "CONTOSO"`)
			require.ErrorContains(t, importErr, tt.wantErrSuffix)
			assert.Nil(t, beleg)
			assert.Equal(t, tablesBefore, bmtest.DumpBmDocTables(t, store.db), "transaction must be rolled back")
			assert.Equal(t, []string{DatabaseFileName}, bmtest.DataDirFiles(t, dataDir), "copied file must be removed again")
		})
	}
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

func TestStore_Import_linksTheOldestUnassignedAsset(t *testing.T) {
	dataDir := t.TempDir()
	bmtest.CopyEmptyDatabase(t, dataDir)
	store := openStore(t, dataDir)
	olderUUID := insertUnassignedAsset(t, store, testFileName)
	newerUUID := insertUnassignedAsset(t, store, "newer-copy.pdf")
	filePath := writeFileToImport(t, "invoice content")
	found, findErr := store.FindImported(t.Context(), filePath)
	require.NoError(t, findErr)
	require.Nil(t, found, "an unassigned asset still needs an analysis to get a Beleg")

	beleg, importErr := store.Import(t.Context(), filePath, testBelegData())

	require.NoError(t, importErr)
	sources := sourceUUIDs(linksToBeleg(t, store, beleg))
	assert.Contains(t, sources, olderUUID)
	assert.NotContains(t, sources, newerUUID)
	assert.Len(t, bmtest.DumpBmDocTables(t, store.db)["BmDoc_Asset"], 2, "no new asset")
	assert.ElementsMatch(t, []string{DatabaseFileName, testFileName, "newer-copy.pdf"}, bmtest.DataDirFiles(t, dataDir))
}

// insertUnassignedAsset mimics a document that BelegManager holds without a Beleg yet.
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
		beleg, importErr := store.Import(t.Context(), writeFileToImport(t, "invoice content"), testBelegData())
		require.NoError(t, importErr)

		return store, beleg
	}
	notFound := func(t *testing.T, store *Store, content string) {
		t.Helper()
		found, err := store.FindImported(t.Context(), writeFileToImport(t, content))
		require.NoError(t, err)
		assert.Nil(t, found)
	}

	t.Run("imported unchanged", func(t *testing.T) {
		store, importedBeleg := setUp(t)

		// The same content in a file of the same name elsewhere counts as the same file.
		found, err := store.FindImported(t.Context(), writeFileToImport(t, "invoice content"))

		require.NoError(t, err)
		assert.Equal(t, importedBeleg, found)
	})

	t.Run("Beleg deleted in BelegManager", func(t *testing.T) {
		store, importedBeleg := setUp(t)
		_, execErr := store.db.ExecContext(t.Context(), "UPDATE BmDoc_Beleg SET deleteState = 1")
		require.NoError(t, execErr)

		found, err := store.FindImported(t.Context(), writeFileToImport(t, "invoice content"))

		require.NoError(t, err)
		require.NotNil(t, found, "a deleted Beleg must not be created again")
		assert.Equal(t, importedBeleg.ID, found.ID)
		assert.True(t, found.IsDeleted())
	})

	t.Run("copy stored with time suffix", func(t *testing.T) {
		store, _ := setUp(t)
		// Same name, different content: stored with a time suffix and found by its internalPath.
		otherFile := writeFileToImport(t, "other invoice")
		otherBeleg, importErr := store.Import(t.Context(), otherFile, testBelegData())
		require.NoError(t, importErr)

		found, err := store.FindImported(t.Context(), otherFile)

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

	t.Run("older asset unassigned, newer asset linked", func(t *testing.T) {
		store, importedBeleg := setUp(t)
		newerUUID := insertUnassignedAsset(t, store, "newer-copy.pdf")
		_, linkErr := store.db.ExecContext(t.Context(), "UPDATE BmDoc_LinkTable SET sourceUuid = ? WHERE targetUuid = ? AND sourceUuid IN (SELECT uuid FROM BmDoc_Asset)", newerUUID, importedBeleg.UUID)
		require.NoError(t, linkErr)

		found, err := store.FindImported(t.Context(), writeFileToImport(t, "invoice content"))

		require.NoError(t, err)
		require.NotNil(t, found, "the Beleg of any asset with the same content counts")
		assert.Equal(t, importedBeleg.ID, found.ID)
	})

	t.Run("linked Beleg missing", func(t *testing.T) {
		store, _ := setUp(t)
		_, execErr := store.db.ExecContext(t.Context(), "DELETE FROM BmDoc_Beleg")
		require.NoError(t, execErr)
		filePath := writeFileToImport(t, "invoice content")

		found, err := store.FindImported(t.Context(), filePath)

		require.NoError(t, err, "a dangling link must not fail the file on every run")
		assert.Nil(t, found)
		reimported, importErr := store.Import(t.Context(), filePath, testBelegData())
		require.NoError(t, importErr)
		assert.Len(t, bmtest.DumpBmDocTables(t, store.db)["BmDoc_Asset"], 2, "the asset with the dangling link is not reused")
		found, err = store.FindImported(t.Context(), filePath)
		require.NoError(t, err)
		require.NotNil(t, found)
		assert.Equal(t, reimported.ID, found.ID, "imported again, then skipped")
	})

	t.Run("file to import missing", func(t *testing.T) {
		store, _ := setUp(t)

		_, err := store.FindImported(t.Context(), filepath.Join(t.TempDir(), testFileName))

		require.ErrorIs(t, err, os.ErrNotExist)
		require.ErrorContains(t, err, "failed to hash file to import")
	})
}

func linksToBeleg(t *testing.T, store *Store, beleg *Beleg) []Link {
	t.Helper()

	var links []Link
	require.NoError(t, store.db.SelectContext(t.Context(), &links, "SELECT * FROM BmDoc_LinkTable WHERE targetUuid = ?", beleg.UUID))

	return links
}

// TestStore_Import_identicalFilesInOneRun: both files are looked up before either is imported.
func TestStore_Import_identicalFilesInOneRun(t *testing.T) {
	dataDir := t.TempDir()
	bmtest.CopyEmptyDatabase(t, dataDir)
	store := openStore(t, dataDir)
	store.now = func() time.Time { return time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC) }
	unassignedUUID := insertUnassignedAsset(t, store, testFileName)
	files := []string{writeFileToImport(t, "invoice content"), writeFileToImport(t, "invoice content")}
	for _, filePath := range files {
		found, findErr := store.FindImported(t.Context(), filePath)
		require.NoError(t, findErr)
		require.Nil(t, found)
	}

	sources := make([]string, 0, len(files))
	for _, filePath := range files {
		beleg, importErr := store.Import(t.Context(), filePath, testBelegData())
		require.NoError(t, importErr)
		sources = append(sources, sourceUUIDs(linksToBeleg(t, store, beleg))...)
	}

	assert.Contains(t, sources, unassignedUUID)
	assets := bmtest.DumpBmDocTables(t, store.db)["BmDoc_Asset"]
	require.Len(t, assets, 2, "the second file gets its own asset")
	assert.Contains(t, sources, assets[1]["uuid"])
	assert.ElementsMatch(t, []string{DatabaseFileName, testFileName, "Azure DI example english invoice_20261201093000.png"},
		bmtest.DataDirFiles(t, dataDir))
}
