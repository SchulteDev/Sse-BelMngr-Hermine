package hermine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

const (
	insertBmDocAssetQuery               = "INSERT OR IGNORE INTO BmDoc_Asset (uuid, name, docType, deleteState, docDate, timestampCreated, sync, needUpSync, needDownSync, targetDocType, ocrState, internalPath, fileSyncState) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)"
	selectBmDocAssetByIDQuery           = "SELECT * FROM BmDoc_Asset WHERE id = ?"
	selectBmDocAssetByInternalPathQuery = "SELECT * FROM BmDoc_Asset WHERE internalPath = ?"

	insertBmDocBelegQuery       = "INSERT OR IGNORE INTO BmDoc_Beleg (uuid, name, docType, deleteState, docDate, timestampCreated, sync, needUpSync, needDownSync, number, amount, netto, vat, comment, belegDate) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"
	updateBmDocBelegQuery       = "UPDATE BmDoc_Beleg SET name = ?, docDate = ?, number = ?, amount = ?, netto = ?, vat = ?, comment = ?, belegDate = ? WHERE id = ?"
	selectBmDocBelegByUUIDQuery = "SELECT * FROM BmDoc_Beleg WHERE uuid = ?"
	selectBmDocBelegByIDQuery   = "SELECT * FROM BmDoc_Beleg WHERE id = ?"

	insertBmDocCategoryQuery       = "INSERT OR IGNORE INTO BmDoc_Kategorie (uuid, name, docType, deleteState, docDate, timestampCreated, sync, needUpSync, needDownSync) VALUES (?,?,?,?,?,?,?,?,?)"
	selectBmDocCategoryByNameQuery = "SELECT * FROM BmDoc_Kategorie WHERE name = ?"

	insertOrIgnoreBmDocLinkTableQuery     = "INSERT OR IGNORE INTO BmDoc_LinkTable (sourceUuid, targetUuid) VALUES (?,?)"
	selectBmDocLinkTableBySourceUUIDQuery = "SELECT * FROM BmDoc_LinkTable WHERE sourceUuid = ?"
	selectBmDocLinkTableByTargetUUIDQuery = "SELECT * FROM BmDoc_LinkTable WHERE targetUuid = ?"
	selectBmDocLinkTableQuery             = "SELECT * FROM BmDoc_LinkTable WHERE sourceUuid = ? AND targetUuid = ?"
)

const (
	logFieldBelegID   = "beleg_id"
	logFieldBelegName = "beleg_name"
)

var errBelegNotFound = errors.New("BmDoc_Beleg not found")

type repository struct {
	q SqlxExecutor
}

func newRepository(q SqlxExecutor) *repository {
	return &repository{q: q}
}

func (r *repository) createIgnoreLink(ctx context.Context, sourceUUID, targetUUID string) error {
	result := make([]*bmDocLink, 0)
	if err := r.q.SelectContext(ctx, &result, selectBmDocLinkTableQuery, sourceUUID, targetUUID); err != nil {
		return fmt.Errorf("failed to search BmDoc_LinkTable for source %s and target %s: %w", sourceUUID, targetUUID, err)
	}
	if len(result) > 0 {
		return nil
	}

	if _, err := r.q.ExecContext(ctx, insertOrIgnoreBmDocLinkTableQuery, sourceUUID, targetUUID); err != nil {
		return fmt.Errorf("failed to link %s and %s in BmDoc_LinkTable: %w", sourceUUID, targetUUID, err)
	}

	return nil
}

func (r *repository) findLinkByBelegAsTarget(ctx context.Context, beleg *bmDocBeleg) ([]bmDocLink, error) {
	result := make([]bmDocLink, 0)
	if err := r.q.SelectContext(ctx, &result, selectBmDocLinkTableByTargetUUIDQuery, beleg.UUID); err != nil {
		return nil, fmt.Errorf("failed to search BmDoc_LinkTable for Beleg %s as target: %w", beleg.UUID, err)
	}

	return result, nil
}

func (r *repository) findAssets(ctx context.Context, belegManagerDirectory *os.File, pathOfFileToImport string) ([]*bmDocAsset, os.FileInfo, error) {
	fileBaseName := filepath.Base(pathOfFileToImport)

	belegManagerFilePath := filepath.Join(belegManagerDirectory.Name(), fileBaseName)
	fileStatInfo, fileStatErr := os.Stat(belegManagerFilePath)
	if fileStatErr != nil && !os.IsNotExist(fileStatErr) {
		return nil, nil, fmt.Errorf("failed to check for file %s: %w", belegManagerFilePath, fileStatErr)
	}

	bmDocAssets := make([]*bmDocAsset, 0)
	if err := r.q.SelectContext(ctx, &bmDocAssets, selectBmDocAssetByInternalPathQuery, fileBaseName); err != nil {
		return nil, nil, fmt.Errorf("failed to search BmDoc_Asset by internalPath %s: %w", fileBaseName, err)
	}

	return bmDocAssets, fileStatInfo, nil
}

func (r *repository) createCategory(ctx context.Context, categoryName string) error {
	timestamp := now().Format(bmDocRFC3339Milli)
	if _, err := r.q.ExecContext(ctx, insertBmDocCategoryQuery, newBmDocUUID(), categoryName, 1, 0, timestamp, timestamp, 1, 1, 0); err != nil {
		return fmt.Errorf("failed to insert BmDoc_Kategorie %q: %w", categoryName, err)
	}

	return nil
}

func (r *repository) linkCategoryToBeleg(ctx context.Context, categoryName string, beleg *bmDocBeleg) error {
	category, err := r.findOrCreateCategory(ctx, categoryName)
	if err != nil {
		return err
	}

	return r.createIgnoreLink(ctx, category.UUID, beleg.UUID)
}

// createBelegWithLinkedAsset copies the file to import into the BelegManager directory and creates the
// BmDoc_Asset, BmDoc_Beleg and their link. copiedFilePath is set as soon as the file was copied, also on error,
// so that the caller can remove it again when the transaction is rolled back.
func (r *repository) createBelegWithLinkedAsset(ctx context.Context, belegManagerDirectory *os.File, pathOfFileToImport string, documentFromAnalysis diDocument) (*bmDocBeleg, string, error) {
	internalFileToImportPath, copyErr := copyFileIntoDirectoryIfTargetDoesNotExist(ctx, pathOfFileToImport, belegManagerDirectory.Name())
	if copyErr != nil {
		return nil, "", copyErr
	}
	copiedFilePath := filepath.Join(belegManagerDirectory.Name(), internalFileToImportPath)

	newAsset, createAssetErr := r.createAsset(ctx, filepath.Base(pathOfFileToImport), internalFileToImportPath)
	if createAssetErr != nil {
		return nil, copiedFilePath, createAssetErr
	}

	beleg, createBelegErr := r.createBeleg(ctx, documentFromAnalysis)
	if createBelegErr != nil {
		return nil, copiedFilePath, createBelegErr
	}

	if createLinkErr := r.createIgnoreLink(ctx, newAsset.UUID, beleg.UUID); createLinkErr != nil {
		return nil, copiedFilePath, createLinkErr
	}

	logctx.From(ctx).InfoContext(ctx, "New Beleg created",
		slog.Any(logFieldBelegID, beleg.ID), slog.String(logFieldBelegName, beleg.Name))
	return beleg, copiedFilePath, nil
}

func (r *repository) createBeleg(ctx context.Context, documentFromAnalysis diDocument) (*bmDocBeleg, error) {
	fields := documentFromAnalysis.Fields

	bmDocUUID := newBmDocUUID()
	invoiceID := fields[fieldInvoiceID].Content
	invoiceDate := fields[fieldInvoiceDate].ValueDate
	name := documentFromAnalysis.createInvoiceName()
	timestamp := now().Format(bmDocRFC3339Milli)
	vat := documentFromAnalysis.getVat()
	gross := documentFromAnalysis.getGross()
	comment := documentFromAnalysis.createComment()
	if _, err := r.q.ExecContext(ctx, insertBmDocBelegQuery, bmDocUUID, name, 3, 0, timestamp, timestamp, 1, 1, 0, invoiceID, gross, 0, vat, comment, invoiceDate); err != nil {
		return nil, fmt.Errorf("failed to insert BmDoc_Beleg: %w", err)
	}

	return r.findBelegByUUID(ctx, bmDocUUID)
}

func (r *repository) updateBeleg(ctx context.Context, documentFromAnalysis diDocument, existingAsset *bmDocAsset) (*bmDocBeleg, error) {
	beleg, findBelegErr := r.findBelegByAsset(ctx, existingAsset)
	if findBelegErr != nil {
		return nil, findBelegErr
	}

	fields := documentFromAnalysis.Fields
	invoiceID := fields[fieldInvoiceID].Content
	invoiceDate := fields[fieldInvoiceDate].ValueDate
	name := documentFromAnalysis.createInvoiceName()
	timestamp := now().Format(bmDocRFC3339Milli)
	vat := documentFromAnalysis.getVat()
	gross := documentFromAnalysis.getGross()
	comment := documentFromAnalysis.createComment()
	if _, err := r.q.ExecContext(ctx, updateBmDocBelegQuery, name, timestamp, invoiceID, gross, 0, vat, comment, invoiceDate, beleg.ID); err != nil {
		return nil, fmt.Errorf("failed to update BmDoc_Beleg %d: %w", beleg.ID, err)
	}

	updatedBeleg, findErr := r.findBelegByID(ctx, beleg.ID)
	if findErr != nil {
		return nil, findErr
	}

	logctx.From(ctx).InfoContext(ctx, "Beleg updated",
		slog.Any(logFieldBelegID, updatedBeleg.ID), slog.String(logFieldBelegName, updatedBeleg.Name))
	return updatedBeleg, nil
}

func (r *repository) findBelegByID(ctx context.Context, id uint32) (*bmDocBeleg, error) {
	doc := bmDocBeleg{}
	if err := r.q.GetContext(ctx, &doc, selectBmDocBelegByIDQuery, id); err != nil {
		return nil, fmt.Errorf("failed to find BmDoc_Beleg with id %d: %w", id, err)
	}

	return &doc, nil
}

func (r *repository) findBelegByUUID(ctx context.Context, uuid string) (*bmDocBeleg, error) {
	doc := bmDocBeleg{}
	if err := r.q.GetContext(ctx, &doc, selectBmDocBelegByUUIDQuery, uuid); err != nil {
		return nil, fmt.Errorf("failed to find BmDoc_Beleg with uuid %s: %w", uuid, err)
	}

	return &doc, nil
}

func (r *repository) findBelegByAsset(ctx context.Context, asset *bmDocAsset) (*bmDocBeleg, error) {
	link, findLinkErr := r.findLinkByAssetAsSource(ctx, asset)
	if findLinkErr != nil {
		return nil, findLinkErr
	}
	if link == nil {
		return nil, fmt.Errorf("%w: no link for BmDoc_Asset %s", errBelegNotFound, asset.UUID)
	}

	return r.findBelegByUUID(ctx, link.TargetUUID)
}

func (r *repository) findLinkByAssetAsSource(ctx context.Context, asset *bmDocAsset) (*bmDocLink, error) {
	result := make([]*bmDocLink, 0)
	if err := r.q.SelectContext(ctx, &result, selectBmDocLinkTableBySourceUUIDQuery, asset.UUID); err != nil {
		return nil, fmt.Errorf("failed to search BmDoc_LinkTable for asset %s as source: %w", asset.UUID, err)
	}

	switch len(result) {
	case 0:
		return nil, nil
	case 1:
		return result[0], nil
	default:
		return nil, fmt.Errorf("BmDoc_LinkTable for asset %s as source exists more than once, check in BelegManager", asset.UUID)
	}
}

func (r *repository) createAsset(ctx context.Context, fileName, internalPath string) (*bmDocAsset, error) {
	timestamp := now().Format(bmDocRFC3339Milli)
	result, execErr := r.q.ExecContext(ctx, insertBmDocAssetQuery, newBmDocUUID(), fileName, 4, 0, timestamp, timestamp, 1, 1, 0, 3, 0, internalPath, 2)
	if execErr != nil {
		return nil, fmt.Errorf("failed to insert BmDoc_Asset %s/%s: %w", fileName, internalPath, execErr)
	}

	newID, lastInsertIDErr := result.LastInsertId()
	if lastInsertIDErr != nil {
		return nil, fmt.Errorf("failed to get ID of new BmDoc_Asset: %w", lastInsertIDErr)
	}
	logctx.From(ctx).DebugContext(ctx, "Created new BmDoc_Asset", slog.Int64("bmdoc_asset_id", newID))

	return r.findAssetByID(ctx, newID)
}

func (r *repository) findAssetByID(ctx context.Context, id int64) (*bmDocAsset, error) {
	asset := bmDocAsset{}
	if err := r.q.GetContext(ctx, &asset, selectBmDocAssetByIDQuery, id); err != nil {
		return nil, fmt.Errorf("failed to find BmDoc_Asset with id %d: %w", id, err)
	}

	return &asset, nil
}

func (r *repository) findOrCreateCategory(ctx context.Context, categoryName string) (*bmDocCategory, error) {
	category, err := r.findCategoryByName(ctx, categoryName)
	if category != nil || err != nil {
		return category, err
	}

	if err := r.createCategory(ctx, categoryName); err != nil {
		return nil, err
	}

	category, err = r.findCategoryByName(ctx, categoryName)
	if err == nil && category == nil {
		err = fmt.Errorf("BmDoc_Kategorie %q not found after inserting it", categoryName)
	}

	return category, err
}

func (r *repository) findCategoryByName(ctx context.Context, categoryName string) (*bmDocCategory, error) {
	result := make([]*bmDocCategory, 0)
	if err := r.q.SelectContext(ctx, &result, selectBmDocCategoryByNameQuery, categoryName); err != nil {
		return nil, fmt.Errorf("failed to search BmDoc_Kategorie %q: %w", categoryName, err)
	}

	switch {
	case len(result) > 1:
		return nil, fmt.Errorf("BmDoc_Kategorie %s exists more than once, check in BelegManager", categoryName)
	case len(result) == 1 && result[0].isDeleted():
		return nil, fmt.Errorf("BmDoc_Kategorie %s is deleted, check in BelegManager", categoryName)
	case len(result) == 1:
		return result[0], nil
	default:
		return nil, nil
	}
}

// createOrUpdateBeleg updates the Beleg of an already imported file or creates a new one. copiedFilePath is
// non-empty if the file to import was copied into the BelegManager directory.
func (r *repository) createOrUpdateBeleg(ctx context.Context, belegManagerDirectory *os.File, pathOfFileToImport string, analysedDocument diDocument) (*bmDocBeleg, string, error) {
	fileToImportStatInfo, fileStatErr := os.Stat(pathOfFileToImport)
	if fileStatErr != nil {
		return nil, "", fmt.Errorf("failed to check for file to import: %w", fileStatErr)
	}

	bmDocAssets, fileInfoForAsset, findAssetErr := r.findAssets(ctx, belegManagerDirectory, pathOfFileToImport)
	if findAssetErr != nil {
		return nil, "", findAssetErr
	}

	if len(bmDocAssets) == 1 && !bmDocAssets[0].isDeleted() && fileInfoForAsset != nil && fileToImportStatInfo.Size() == fileInfoForAsset.Size() {
		beleg, err := r.updateBeleg(ctx, analysedDocument, bmDocAssets[0])
		return beleg, "", err
	}

	return r.createBelegWithLinkedAsset(ctx, belegManagerDirectory, pathOfFileToImport, analysedDocument)
}
