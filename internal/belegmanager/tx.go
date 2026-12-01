package belegmanager

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
	"github.com/jmoiron/sqlx"
)

// Tx is a database transaction for importing documents. Files copied into the data directory within the
// transaction are removed again when it is rolled back. A Tx must not be used concurrently.
type Tx struct {
	tx          *sqlx.Tx
	repo        *repository
	dataDir     string
	now         func() time.Time
	copiedFiles []string
	committed   bool
}

// Begin starts a transaction. The caller must call Rollback (e.g. deferred), which is a no-op after Commit.
func (s *Store) Begin(ctx context.Context) (*Tx, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to begin database transaction: %w", err)
	}

	return &Tx{tx: tx, repo: newRepository(tx, s.now), dataDir: s.dataDir, now: s.now}, nil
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
		if err := os.Remove(copiedFile); err != nil {
			errs = append(errs, fmt.Errorf("failed to remove copied file: %w", err))
		}
	}
	t.copiedFiles = nil

	return errors.Join(errs...)
}

// CreateOrUpdateBeleg updates the Beleg of an already imported file or creates a new one. A file counts as
// already imported if exactly one non-deleted BmDoc_Asset has its base name as internalPath and the file of
// that name in the data directory has the same size. Otherwise the file is copied into the data directory and
// a BmDoc_Asset, a BmDoc_Beleg and their link are created.
func (t *Tx) CreateOrUpdateBeleg(ctx context.Context, filePath string, data BelegData) (*Beleg, error) {
	fileToImportInfo, statErr := os.Stat(filePath)
	if statErr != nil {
		return nil, fmt.Errorf("failed to check for file to import: %w", statErr)
	}

	fileBaseName := filepath.Base(filePath)
	existingFilePath := filepath.Join(t.dataDir, fileBaseName)
	existingFileInfo, existingStatErr := os.Stat(existingFilePath)
	if existingStatErr != nil && !errors.Is(existingStatErr, os.ErrNotExist) {
		return nil, fmt.Errorf("failed to check for file %s: %w", existingFilePath, existingStatErr)
	}

	assets, findAssetErr := t.repo.findAssetsByInternalPath(ctx, fileBaseName)
	if findAssetErr != nil {
		return nil, findAssetErr
	}

	if len(assets) == 1 && !assets[0].IsDeleted() && existingFileInfo != nil && fileToImportInfo.Size() == existingFileInfo.Size() {
		return t.repo.updateBeleg(ctx, data, assets[0])
	}

	return t.createBelegWithLinkedAsset(ctx, filePath, data)
}

// LinkCategory links the category categoryName to beleg, creating the category if it does not exist yet.
func (t *Tx) LinkCategory(ctx context.Context, categoryName string, beleg *Beleg) error {
	return t.repo.linkCategoryToBeleg(ctx, categoryName, beleg)
}

func (t *Tx) createBelegWithLinkedAsset(ctx context.Context, filePath string, data BelegData) (*Beleg, error) {
	internalPath, copyErr := copyFileIntoDirectory(ctx, filePath, t.dataDir, t.now())
	if copyErr != nil {
		return nil, copyErr
	}
	t.copiedFiles = append(t.copiedFiles, filepath.Join(t.dataDir, internalPath))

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
