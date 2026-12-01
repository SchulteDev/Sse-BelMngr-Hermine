# 4. Single SQLite writer and one transaction per document with file compensation

- Status: Accepted
- Date: 2026-12-01

## Context

Analysis by Azure takes seconds per file and benefits from concurrency; SQLite allows one writer at
a time. Importing a document touches several tables (asset, Beleg, categories, links) and copies the
file into the data directory. A failed import could commit half-written rows and leave the copied
file behind.

## Decision

- Analyze up to `--concurrency` files at a time (`errgroup.SetLimit`), but serialize all database
  access (re-import lookups, transactions, backups) with a one-slot semaphore in the
  `belegmanager.Store` that honors cancellation.
- Import each analyzed document in its own transaction, `Store.Import`: create the Beleg, link the
  asset and the categories, commit; on any error roll back.
- The transaction records the files it copied into the data directory and removes them on rollback.
  All such writes go through an `os.Root` confined to the data directory.

## Consequences

- A failed document leaves neither rows nor files behind; other documents are unaffected.
- No `SQLITE_BUSY` contention between Hermine's own goroutines; throughput is bounded by Azure.
- A hard kill during a transaction can leave a copied file without an asset (SQLite rolls the
  database back on the next open).
