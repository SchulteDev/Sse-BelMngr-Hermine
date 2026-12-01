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

// Tx also removes the files it copied into the data directory on Rollback; it is not safe for concurrent use.
type Tx struct {
	tx   *sqlx.Tx
	repo *repository
	root *os.Root
	now  func() time.Time

	copiedFiles []string
	committed   bool
}

// Begin's caller must defer Rollback, which is a no-op after Commit.
func (s *Store) Begin(ctx context.Context) (*Tx, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to begin database transaction: %w", err)
	}

	return &Tx{tx: tx, repo: newRepository(tx, s.now), root: s.root, now: s.now}, nil
}

func (t *Tx) Commit() error {
	if err := t.tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}
	t.committed = true

	return nil
}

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

// FindImported matches assets by name or internalPath (copies carry a time suffix) and content. It returns a linked
// Beleg even if deleted, so that one the user deleted is not created again, else the oldest unassigned asset.
func (s *Store) FindImported(ctx context.Context, filePath string) (*Beleg, *Asset, error) {
	repo := newRepository(s.db, s.now)
	assets, findErr := findImportedAssets(ctx, repo, s.root, filePath)
	if findErr != nil {
		return nil, nil, findErr
	}

	var unassigned *Asset
	for _, asset := range assets {
		linkedBeleg, belegErr := repo.findBelegByAsset(ctx, asset)
		if errors.Is(belegErr, errBelegNotFound) {
			if unassigned == nil {
				unassigned = asset
			}
			continue
		}
		if belegErr != nil {
			return nil, nil, belegErr
		}

		return linkedBeleg, nil, nil
	}

	return nil, unassigned, nil
}

// CreateBeleg copies the file anew if existing is nil or got a Beleg since FindImported, e.g. from an identical file.
func (t *Tx) CreateBeleg(ctx context.Context, filePath string, data BelegData, existing *Asset) (*Beleg, error) {
	asset, assetErr := t.unlinked(ctx, existing)
	if assetErr != nil {
		return nil, assetErr
	}
	if asset == nil {
		internalPath, copyErr := copyFileIntoRoot(ctx, filePath, t.root, t.now())
		if copyErr != nil {
			return nil, copyErr
		}
		t.copiedFiles = append(t.copiedFiles, internalPath)

		newAsset, createAssetErr := t.repo.createAsset(ctx, filepath.Base(filePath), internalPath)
		if createAssetErr != nil {
			return nil, createAssetErr
		}
		asset = newAsset
	}

	beleg, createBelegErr := t.repo.createBeleg(ctx, data)
	if createBelegErr != nil {
		return nil, createBelegErr
	}
	if createLinkErr := t.repo.createIgnoreLink(ctx, asset.UUID, beleg.UUID); createLinkErr != nil {
		return nil, createLinkErr
	}

	logctx.From(ctx).InfoContext(ctx, "New Beleg created",
		slog.Any(logFieldBelegID, beleg.ID), slog.String(logFieldBelegName, beleg.Name))
	return beleg, nil
}

// LinkCategory creates the category if it does not exist yet.
func (t *Tx) LinkCategory(ctx context.Context, categoryName string, beleg *Beleg) error {
	return t.repo.linkCategoryToBeleg(ctx, categoryName, beleg)
}

func (t *Tx) unlinked(ctx context.Context, asset *Asset) (*Asset, error) {
	if asset == nil {
		return nil, nil
	}
	link, err := t.repo.findLinkByAssetAsSource(ctx, asset)
	if err != nil || link != nil {
		return nil, err
	}

	return asset, nil
}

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
