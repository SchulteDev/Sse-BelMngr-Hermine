# 4. Single SQLite writer and one transaction per document with file compensation

- Status: Accepted
- Date: 2026-12-01

## Context

Analysis by Azure takes seconds per file and benefits from concurrency; writing to SQLite does
not, because SQLite allows one writer at a time. Importing a document touches several tables
(asset, Beleg, categories, links) and also copies the file into the data directory. Previously a
failed import could commit half-written rows and leave the copied file behind.

## Decision

- Analyze up to `--concurrency` files at a time (`errgroup.SetLimit`), but serialize all writes
  with a one-slot semaphore that also respects context cancellation.
- Import each analyzed document in its own transaction: `Begin`, create or update the Beleg, link
  categories, `Commit`. `Rollback` is always deferred and is a no-op after `Commit`.
- `belegmanager.Tx` records the files it copied into the data directory and removes them on
  `Rollback` (compensation for the non-transactional file system). All such writes go through an
  `os.Root` confined to the data directory.

## Consequences

- A failed document leaves neither rows nor files behind; other documents are unaffected.
- No `SQLITE_BUSY` contention between Hermine's own goroutines.
- Throughput is bounded by Azure, not by the single writer.
- A hard kill during a transaction can leave a copied file without an asset (the database itself
  is rolled back by SQLite on the next open).
- The importer depends on small `Store`/`Tx` interfaces and is unit-tested with fakes.

Update 2026-12-01: the `Store`/`Tx` interfaces were removed (single implementation); the importer
uses `*belegmanager.Store`/`*belegmanager.Tx` directly and is tested against the SQLite fixture.
