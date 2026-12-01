package belegmanager

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

// Tx is a database transaction for importing documents. Files copied into the data directory within the
// transaction are removed again when it is rolled back. A Tx must not be used concurrently.
type Tx struct {
	tx   *sqlx.Tx
	repo *repository
	root *os.Root
	now  func() time.Time
	// copiedFiles are the names of the files copied into root.
	copiedFiles []string
	committed   bool
}

// Begin starts a transaction. The caller must call Rollback (e.g. deferred), which is a no-op after Commit.
func (s *Store) Begin(ctx context.Context) (*Tx, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to begin database transaction: %w", err)
	}

	return &Tx{tx: tx, repo: newRepository(tx, s.now), root: s.root, now: s.now}, nil
}

// Commit commits the transaction.
func (t *Tx) Commit() error {
	if err := t.tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}
	t.committed = true

	return nil
}

// Rollback rolls the transaction back and removes the files copied into the data directory within it.
// After a successful Commit it does nothing.
func (t *Tx) Rollback() error {
	if t.committed {
		return nil
	}

	var errs []error
	if err := t.tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		errs = append(errs, fmt.Errorf("failed to roll back transaction: %w", err))
	}
	for _, copiedFile := range t.copiedFiles {
		if err := t.root.Remove(copiedFile); err != nil {
			errs = append(errs, fmt.Errorf("failed to remove copied file: %w", err))
		}
	}
	t.copiedFiles = nil

	return errors.Join(errs...)
}

// CreateOrUpdateBeleg updates the Beleg of an already imported file or creates a new one. A file counts as
// already imported if a non-deleted BmDoc_Asset named like it (by name or internalPath, so copies stored with a
// time suffix are found too) refers to a file in the data directory with the same content (SHA-256). If that asset
// has no Beleg yet (e.g. a document BelegManager holds unassigned), a new Beleg is created and linked to it.
// Otherwise the file is copied into the data directory and a BmDoc_Asset, a BmDoc_Beleg and their link are created.
func (t *Tx) CreateOrUpdateBeleg(ctx context.Context, filePath string, data BelegData) (*Beleg, error) {
	asset, findErr := findImportedAsset(ctx, t.repo, t.root, filePath)
	if findErr != nil {
		return nil, findErr
	}
	if asset == nil {
		return t.createBelegWithLinkedAsset(ctx, filePath, data)
	}

	beleg, updateErr := t.repo.updateBeleg(ctx, data, asset)
	if errors.Is(updateErr, errBelegNotFound) {
		return t.createBelegForAsset(ctx, data, asset)
	}

	return beleg, updateErr
}

// FindImportedBeleg returns the Beleg of the file at filePath if the file is already imported unchanged: a
// non-deleted BmDoc_Asset named like it (by name or internalPath) refers to a file in the data directory with the
// same content (SHA-256), and that asset is linked to a Beleg. The first such asset is considered, as by
// Tx.CreateOrUpdateBeleg. The linked Beleg is returned even if it is marked as deleted in BelegManager, so that a
// Beleg the user deleted is not created again. It returns nil, nil if the file is not imported yet or its asset has
// no Beleg (CreateOrUpdateBeleg then creates one).
func (s *Store) FindImportedBeleg(ctx context.Context, filePath string) (*Beleg, error) {
	repo := newRepository(s.db, s.now)
	asset, findErr := findImportedAsset(ctx, repo, s.root, filePath)
	if findErr != nil || asset == nil {
		return nil, findErr
	}

	beleg, belegErr := repo.findBelegByAsset(ctx, asset)
	if errors.Is(belegErr, errBelegNotFound) {
		return nil, nil
	}

	return beleg, belegErr
}

// LinkCategory links the category categoryName to beleg, creating the category if it does not exist yet.
func (t *Tx) LinkCategory(ctx context.Context, categoryName string, beleg *Beleg) error {
	return t.repo.linkCategoryToBeleg(ctx, categoryName, beleg)
}

func (t *Tx) createBelegWithLinkedAsset(ctx context.Context, filePath string, data BelegData) (*Beleg, error) {
	internalPath, copyErr := copyFileIntoRoot(ctx, filePath, t.root, t.now())
	if copyErr != nil {
		return nil, copyErr
	}
	t.copiedFiles = append(t.copiedFiles, internalPath)

	newAsset, createAssetErr := t.repo.createAsset(ctx, filepath.Base(filePath), internalPath)
	if createAssetErr != nil {
		return nil, createAssetErr
	}

	beleg, createBelegErr := t.repo.createBeleg(ctx, data)
	if createBelegErr != nil {
		return nil, createBelegErr
	}

	if createLinkErr := t.repo.createIgnoreLink(ctx, newAsset.UUID, beleg.UUID); createLinkErr != nil {
		return nil, createLinkErr
	}

	logctx.From(ctx).InfoContext(ctx, "New Beleg created",
		slog.Any(logFieldBelegID, beleg.ID), slog.String(logFieldBelegName, beleg.Name))
	return beleg, nil
}

// createBelegForAsset creates a Beleg for an asset that already exists in the data directory and links them.
func (t *Tx) createBelegForAsset(ctx context.Context, data BelegData, asset *Asset) (*Beleg, error) {
	beleg, createBelegErr := t.repo.createBeleg(ctx, data)
	if createBelegErr != nil {
		return nil, createBelegErr
	}
	if createLinkErr := t.repo.createIgnoreLink(ctx, asset.UUID, beleg.UUID); createLinkErr != nil {
		return nil, createLinkErr
	}

	logctx.From(ctx).InfoContext(ctx, "New Beleg created for existing asset",
		slog.Any(logFieldBelegID, beleg.ID), slog.String(logFieldBelegName, beleg.Name))
	return beleg, nil
}

// findImportedAsset returns the first (oldest) non-deleted asset that is named like the file at filePath (by name
// or internalPath) and refers to a file in root with the same content, or nil if there is none.
func findImportedAsset(ctx context.Context, repo *repository, root *os.Root, filePath string) (*Asset, error) {
	assets, findAssetErr := repo.findAssetsByFileName(ctx, filepath.Base(filePath))
	if findAssetErr != nil {
		return nil, findAssetErr
	}

	for _, asset := range assets {
		if asset.IsDeleted() || asset.InternalPath == nil || !filepath.IsLocal(*asset.InternalPath) {
			continue
		}
		sameContent, compareErr := hasSameContent(root, filePath, *asset.InternalPath)
		if compareErr != nil {
			return nil, compareErr
		}
		if sameContent {
			return asset, nil
		}
	}

	return nil, nil
}

// hasSameContent reports whether root contains a file named name with the same content as the file to import at
// filePath.
func hasSameContent(root *os.Root, filePath, name string) (bool, error) {
	fileToImportInfo, statErr := os.Stat(filePath)
	if statErr != nil {
		return false, fmt.Errorf("failed to check for file to import: %w", statErr)
	}
	existingFileInfo, existingStatErr := root.Stat(name)
	if errors.Is(existingStatErr, os.ErrNotExist) {
		return false, nil
	}
	if existingStatErr != nil {
		return false, fmt.Errorf("failed to check for file %s in the data directory: %w", name, existingStatErr)
	}
	if fileToImportInfo.Size() != existingFileInfo.Size() {
		return false, nil // cannot have the same content
	}

	fileToImportHash, hashErr := hashFile(os.Open(filePath))
	if hashErr != nil {
		return false, fmt.Errorf("failed to hash file to import: %w", hashErr)
	}
	existingFileHash, existingHashErr := hashFile(root.Open(name))
	if existingHashErr != nil {
		return false, fmt.Errorf("failed to hash file %s in the data directory: %w", name, existingHashErr)
	}

	return bytes.Equal(fileToImportHash, existingFileHash), nil
}

// hashFile returns the SHA-256 of the file opened by os.Open or os.Root.Open, and closes it.
func hashFile(file *os.File, openErr error) ([]byte, error) {
	if openErr != nil {
		return nil, openErr
	}

	h := sha256.New()
	_, copyErr := io.Copy(h, file)
	if err := errors.Join(copyErr, file.Close()); err != nil {
		return nil, err
	}

	return h.Sum(nil), nil
}
