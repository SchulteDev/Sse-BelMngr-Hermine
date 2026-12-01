# 3. `VACUUM INTO` backups with opt-in pruning

- Status: Accepted
- Date: 2026-12-01

## Context

Hermine writes into a database it does not own and that holds the user's tax receipts. Before each
run it copied `BelegManager.db4` byte by byte, which is not a consistent snapshot if another process
has the database open or a journal is pending. Backups also piled up (one per run); a retention
limit with a default of 10 was proposed.

## Decision

- Back up with SQLite `VACUUM INTO 'BelegManager-schultedevbackup-<yyyyMMddHHmmss.SSS>.db4'` next to
  the database, after the schema has been validated and before anything is written. The run's CSV
  import log carries the same timestamp. `VACUUM INTO` refuses an existing backup file with the same
  name, so it is never overwritten. A failed backup aborts the run.
- Pruning is opt-in: `--keep-backups N` deletes all but the N newest backups (matched by the exact
  name pattern and a parsable timestamp, with or without the milliseconds older versions did not
  write); the default `0` keeps all of them. Pruning failures are
  only warnings.

## Consequences

- Every run has a consistent restore point; undoing a run means restoring its backup.
- Hermine never deletes user files unless asked to.
- Backups accumulate (roughly one database size per run) until the user sets `--keep-backups` or
  removes them.
- `VACUUM INTO` needs free disk space for a full copy.
