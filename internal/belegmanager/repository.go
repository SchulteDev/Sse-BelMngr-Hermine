package belegmanager

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

const (
	insertBmDocAssetQuery           = "INSERT OR IGNORE INTO BmDoc_Asset (uuid, name, docType, deleteState, docDate, timestampCreated, sync, needUpSync, needDownSync, targetDocType, ocrState, internalPath, fileSyncState) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)"
	selectBmDocAssetByIDQuery       = "SELECT * FROM BmDoc_Asset WHERE id = ?"
	selectBmDocAssetByFileNameQuery = "SELECT * FROM BmDoc_Asset WHERE name = ? OR internalPath = ? ORDER BY id"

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

// repository runs the queries on the BmDoc_* tables.
type repository struct {
	q   queryer
	now func() time.Time
}

func newRepository(q queryer, now func() time.Time) *repository {
	return &repository{q: q, now: now}
}

func (r *repository) timestamp() string {
	return r.now().Format(bmDocRFC3339Milli)
}

func (r *repository) createIgnoreLink(ctx context.Context, sourceUUID, targetUUID string) error {
	result := make([]*Link, 0)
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

func (r *repository) findLinksByBelegAsTarget(ctx context.Context, beleg *Beleg) ([]Link, error) {
	result := make([]Link, 0)
	if err := r.q.SelectContext(ctx, &result, selectBmDocLinkTableByTargetUUIDQuery, beleg.UUID); err != nil {
		return nil, fmt.Errorf("failed to search BmDoc_LinkTable for Beleg %s as target: %w", beleg.UUID, err)
	}

	return result, nil
}

// findAssetsByFileName returns the assets whose name or internalPath is fileName, oldest first.
func (r *repository) findAssetsByFileName(ctx context.Context, fileName string) ([]*Asset, error) {
	assets := make([]*Asset, 0)
	if err := r.q.SelectContext(ctx, &assets, selectBmDocAssetByFileNameQuery, fileName, fileName); err != nil {
		return nil, fmt.Errorf("failed to search BmDoc_Asset by file name %s: %w", fileName, err)
	}

	return assets, nil
}

func (r *repository) createCategory(ctx context.Context, categoryName string) error {
	timestamp := r.timestamp()
	if _, err := r.q.ExecContext(ctx, insertBmDocCategoryQuery, newBmDocUUID(), categoryName, 1, 0, timestamp, timestamp, 1, 1, 0); err != nil {
		return fmt.Errorf("failed to insert BmDoc_Kategorie %q: %w", categoryName, err)
	}

	return nil
}

func (r *repository) linkCategoryToBeleg(ctx context.Context, categoryName string, beleg *Beleg) error {
	category, err := r.findOrCreateCategory(ctx, categoryName)
	if err != nil {
		return err
	}

	return r.createIgnoreLink(ctx, category.UUID, beleg.UUID)
}

func (r *repository) createBeleg(ctx context.Context, data BelegData) (*Beleg, error) {
	bmDocUUID := newBmDocUUID()
	timestamp := r.timestamp()
	if _, err := r.q.ExecContext(ctx, insertBmDocBelegQuery, bmDocUUID, data.Name, 3, 0, timestamp, timestamp, 1, 1, 0, data.Number, data.Amount, 0, data.VAT, data.Comment, data.Date); err != nil {
		return nil, fmt.Errorf("failed to insert BmDoc_Beleg: %w", err)
	}

	return r.findBelegByUUID(ctx, bmDocUUID)
}

func (r *repository) updateBeleg(ctx context.Context, data BelegData, existingAsset *Asset) (*Beleg, error) {
	beleg, findBelegErr := r.findBelegByAsset(ctx, existingAsset)
	if findBelegErr != nil {
		return nil, findBelegErr
	}

	if _, err := r.q.ExecContext(ctx, updateBmDocBelegQuery, data.Name, r.timestamp(), data.Number, data.Amount, 0, data.VAT, data.Comment, data.Date, beleg.ID); err != nil {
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

func (r *repository) findBelegByID(ctx context.Context, id uint32) (*Beleg, error) {
	doc := Beleg{}
	if err := r.q.GetContext(ctx, &doc, selectBmDocBelegByIDQuery, id); err != nil {
		return nil, fmt.Errorf("failed to find BmDoc_Beleg with id %d: %w", id, err)
	}

	return &doc, nil
}

func (r *repository) findBelegByUUID(ctx context.Context, uuid string) (*Beleg, error) {
	doc := Beleg{}
	if err := r.q.GetContext(ctx, &doc, selectBmDocBelegByUUIDQuery, uuid); err != nil {
		return nil, fmt.Errorf("failed to find BmDoc_Beleg with uuid %s: %w", uuid, err)
	}

	return &doc, nil
}

func (r *repository) findBelegByAsset(ctx context.Context, asset *Asset) (*Beleg, error) {
	link, findLinkErr := r.findLinkByAssetAsSource(ctx, asset)
	if findLinkErr != nil {
		return nil, findLinkErr
	}
	if link == nil {
		return nil, fmt.Errorf("%w: no link for BmDoc_Asset %s", errBelegNotFound, asset.UUID)
	}

	return r.findBelegByUUID(ctx, link.TargetUUID)
}

func (r *repository) findLinkByAssetAsSource(ctx context.Context, asset *Asset) (*Link, error) {
	result := make([]*Link, 0)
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

func (r *repository) createAsset(ctx context.Context, fileName, internalPath string) (*Asset, error) {
	timestamp := r.timestamp()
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

func (r *repository) findAssetByID(ctx context.Context, id int64) (*Asset, error) {
	asset := Asset{}
	if err := r.q.GetContext(ctx, &asset, selectBmDocAssetByIDQuery, id); err != nil {
		return nil, fmt.Errorf("failed to find BmDoc_Asset with id %d: %w", id, err)
	}

	return &asset, nil
}

func (r *repository) findOrCreateCategory(ctx context.Context, categoryName string) (*Category, error) {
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

func (r *repository) findCategoryByName(ctx context.Context, categoryName string) (*Category, error) {
	result := make([]*Category, 0)
	if err := r.q.SelectContext(ctx, &result, selectBmDocCategoryByNameQuery, categoryName); err != nil {
		return nil, fmt.Errorf("failed to search BmDoc_Kategorie %q: %w", categoryName, err)
	}

	switch {
	case len(result) > 1:
		return nil, fmt.Errorf("BmDoc_Kategorie %s exists more than once, check in BelegManager", categoryName)
	case len(result) == 1 && result[0].IsDeleted():
		return nil, fmt.Errorf("BmDoc_Kategorie %s is deleted, check in BelegManager", categoryName)
	case len(result) == 1:
		return result[0], nil
	default:
		return nil, nil
	}
}
