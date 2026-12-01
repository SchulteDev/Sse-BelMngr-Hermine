# 3. `VACUUM INTO` backups with opt-in pruning

- Status: Accepted
- Date: 2026-12-01

## Context

Hermine writes into a database it does not own that holds the user's tax receipts. A byte copy of
`BelegManager.db4` is not a consistent snapshot if another process has the database open or a
journal is pending. One backup per run piles up; a default retention limit was proposed.

## Decision

- Back up with SQLite `VACUUM INTO` next to the database, after the schema check and before the
  first write, e.g. `BelegManager-schultedevbackup-20261201095520.417.db4`. The run's CSV import log
  carries the same timestamp. `VACUUM INTO` refuses an existing file, so a backup is never
  overwritten. A failed backup aborts the run.
- Pruning is opt-in: `--keep-backups N` deletes all but the N newest backups (recognized by name and
  a parsable timestamp); the default `0` keeps all. Pruning failures are warnings.

## Consequences

- Every run has a consistent restore point; undoing a run means restoring its backup.
- Hermine deletes no user files unless asked to.
- Backups accumulate (about one database size per run) until the user sets `--keep-backups` or
  removes them; `VACUUM INTO` needs free space for a full copy.
