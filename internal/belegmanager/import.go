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
	"slices"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

// FindImported returns the Beleg linked to an asset matching the file, even a deleted Beleg, so that one the user
// deleted is not created again; nil if the file is not imported.
func (s *Store) FindImported(ctx context.Context, filePath string) (*Beleg, error) {
	if err := s.lockDB(ctx); err != nil {
		return nil, err
	}
	defer s.unlockDB()

	repo := s.repository(s.db)
	assets, findErr := findImportedAssets(ctx, repo, s.root, filePath)
	if findErr != nil {
		return nil, findErr
	}
	for _, asset := range assets {
		beleg, belegErr := repo.findBelegByAsset(ctx, asset)
		if errors.Is(belegErr, errBelegNotFound) {
			continue
		}

		return beleg, belegErr
	}

	return nil, nil
}

// Import creates a Beleg for the file in one transaction, linked to the oldest unassigned asset matching the file or
// else to a new copy of it, and to data.Categories. It looks the file up again: an identical file imported since
// FindImported may have claimed the unassigned asset.
func (s *Store) Import(ctx context.Context, filePath string, data BelegData) (_ *Beleg, err error) {
	if err := s.lockDB(ctx); err != nil {
		return nil, err
	}
	defer s.unlockDB()

	t, err := s.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, t.rollback()) }()

	beleg, err := t.importBeleg(ctx, filePath, data)
	if err != nil {
		return nil, err
	}
	if err := t.commit(); err != nil {
		return nil, err
	}
	logctx.From(ctx).DebugContext(ctx, "Transaction committed")
	logctx.From(ctx).InfoContext(ctx, "New Beleg created",
		slog.Any(logFieldBelegID, beleg.ID), slog.String(logFieldBelegName, beleg.Name))
	return beleg, nil
}

func (s *Store) lockDB(ctx context.Context) error {
	select {
	case s.dbLock <- struct{}{}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("waiting for the database: %w", context.Cause(ctx))
	}
}

func (s *Store) unlockDB() {
	<-s.dbLock
}

func (s *Store) repository(q queryer) *repository {
	if s.wrapQueryer != nil {
		q = s.wrapQueryer(q)
	}

	return newRepository(q, s.now)
}

// tx also removes the files it copied into the data directory on rollback.
type tx struct {
	tx   *sqlx.Tx
	repo *repository
	root *os.Root
	now  func() time.Time

	copiedFiles []string
	committed   bool
}

// begin's caller must defer rollback, which is a no-op after commit.
func (s *Store) begin(ctx context.Context) (*tx, error) {
	sqlTx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to begin database transaction: %w", err)
	}

	return &tx{tx: sqlTx, repo: s.repository(sqlTx), root: s.root, now: s.now}, nil
}

func (t *tx) commit() error {
	if err := t.tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}
	t.committed = true

	return nil
}

func (t *tx) rollback() error {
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

func (t *tx) importBeleg(ctx context.Context, filePath string, data BelegData) (*Beleg, error) {
	asset, assetErr := t.asset(ctx, filePath)
	if assetErr != nil {
		return nil, assetErr
	}

	beleg, createBelegErr := t.repo.createBeleg(ctx, data)
	if createBelegErr != nil {
		return nil, createBelegErr
	}
	if createLinkErr := t.repo.createIgnoreLink(ctx, asset.UUID, beleg.UUID); createLinkErr != nil {
		return nil, createLinkErr
	}
	for _, name := range data.Categories {
		if err := t.repo.linkCategoryToBeleg(ctx, name, beleg); err != nil {
			return nil, fmt.Errorf("failed to link category %q: %w", name, err)
		}
	}

	return beleg, nil
}

// asset returns the oldest unassigned asset matching the file, else a new asset for a copy of the file.
func (t *tx) asset(ctx context.Context, filePath string) (*Asset, error) {
	assets, findErr := findImportedAssets(ctx, t.repo, t.root, filePath)
	if findErr != nil {
		return nil, findErr
	}
	for _, asset := range assets {
		link, linkErr := t.repo.findLinkByAssetAsSource(ctx, asset)
		if linkErr != nil {
			return nil, linkErr
		}
		if link == nil {
			return asset, nil
		}
	}

	internalPath, copyErr := copyFileIntoRoot(ctx, filePath, t.root, t.now())
	if copyErr != nil {
		return nil, copyErr
	}
	t.copiedFiles = append(t.copiedFiles, internalPath)

	return t.repo.createAsset(ctx, filepath.Base(filePath), internalPath)
}

// findImportedAssets matches by name or internalPath (copies carry a time suffix) and content, oldest first.
func findImportedAssets(ctx context.Context, repo *repository, root *os.Root, filePath string) ([]*Asset, error) {
	assets, findAssetErr := repo.findAssetsByFileName(ctx, filepath.Base(filePath))
	if findAssetErr != nil {
		return nil, findAssetErr
	}
	assets = slices.DeleteFunc(assets, func(asset *Asset) bool {
		return asset.IsDeleted() || asset.InternalPath == nil || !filepath.IsLocal(*asset.InternalPath)
	})
	if len(assets) == 0 {
		return nil, nil
	}

	hash, size, hashErr := hashFile(os.Open(filePath))
	if hashErr != nil {
		return nil, fmt.Errorf("failed to hash file to import: %w", hashErr)
	}
	var imported []*Asset
	for _, asset := range assets {
		same, compareErr := sameContent(root, *asset.InternalPath, hash, size)
		if compareErr != nil {
			return nil, compareErr
		}
		if same {
			imported = append(imported, asset)
		}
	}

	return imported, nil
}

func sameContent(root *os.Root, name string, hash []byte, size int64) (bool, error) {
	info, statErr := root.Stat(name)
	if errors.Is(statErr, os.ErrNotExist) {
		return false, nil
	}
	if statErr != nil {
		return false, fmt.Errorf("failed to check for file %s in the data directory: %w", name, statErr)
	}
	if info.Size() != size {
		return false, nil
	}

	existingHash, _, hashErr := hashFile(root.Open(name))
	if hashErr != nil {
		return false, fmt.Errorf("failed to hash file %s in the data directory: %w", name, hashErr)
	}

	return bytes.Equal(hash, existingHash), nil
}

// hashFile takes the results of os.Open or os.Root.Open and closes the file.
func hashFile(file *os.File, openErr error) ([]byte, int64, error) {
	if openErr != nil {
		return nil, 0, openErr
	}

	h := sha256.New()
	size, copyErr := io.Copy(h, file)
	if err := errors.Join(copyErr, file.Close()); err != nil {
		return nil, 0, err
	}

	return h.Sum(nil), size, nil
}
