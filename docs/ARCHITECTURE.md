# Architecture

Hermine is a single-binary Go CLI. A run analyzes local invoice files with Azure AI Document
Intelligence and writes the results into the SQLite database and data directory of the third-party
desktop app "SteuerSparErklärung BelegManager". User-visible behavior: [README](../README.md);
decisions: [ADRs](adr).

## Components

```mermaid
flowchart LR
    main["main.go<br/>signals, build info"] --> cli
    cli["internal/cli<br/>flags, config, run"] --> importer
    cli --> docintel
    cli --> belegmanager
    importer["internal/importer<br/>worker pool, mapping, CSV log"] --> docintel
    importer --> belegmanager
    docintel["internal/docintel<br/>REST client, result types"] -->|HTTPS| azure[("Azure AI<br/>Document Intelligence")]
    belegmanager["internal/belegmanager<br/>store, backup, transactions"] -->|SQL| db[("BelegManager.db4")]
    belegmanager -->|copy files| datadir[["data directory"]]
```

| Package                 | Responsibility                                                                                    |
|-------------------------|---------------------------------------------------------------------------------------------------|
| `main`                  | Signal context (Ctrl-C, SIGTERM); build info from `-ldflags -X` or `debug.ReadBuildInfo`.         |
| `internal/cli`          | Cobra command, flags, environment and `.env` ([ADR 0007](adr/0007-configuration-without-viper.md)), default paths per OS, logger, `runImport`, exit codes. |
| `internal/docintel`     | REST client for the `prebuilt-invoice` model ([ADR 0001](adr/0001-raw-rest-client-for-document-intelligence.md)); result types and field accessors. |
| `internal/belegmanager` | `Store` (open, validate, backup, pruning, re-import lookup) and `Tx` (Beleg, asset, categories, links; file compensation); test helpers in `bmtest`. |
| `internal/importer`     | Worker pool over an `Analyzer` (the Azure boundary) and the `Store`; invoice → `BelegData` mapping; CSV import log. |
| `internal/logctx`       | Carries the `*slog.Logger` in the `context.Context`.                                              |

- `docintel` and `belegmanager` do not know each other; `importer` connects them and is tested with
  a fake `Analyzer` against a real `Store` on a copy of the fixture database.
- Only `main.go` is at the root, so that `go install …@latest` works.

## Run Sequence

```mermaid
sequenceDiagram
    participant CLI as cli
    participant BM as belegmanager.Store
    participant IM as importer
    participant DI as docintel.Client
    CLI ->> CLI: PreRunE: load .env, apply env vars, validate
    CLI ->> CLI: glob files (stop with exit 0 if none)
    CLI ->> BM: Open (validate schema)
    CLI ->> BM: Backup (VACUUM INTO), PruneBackups
    CLI ->> IM: Run(files)
    par up to --concurrency files
        IM ->> BM: FindImported (skip the file if it has a Beleg)
        IM ->> DI: Analyze(file)
        DI -->> IM: AnalyzeResult
        IM ->> BM: Begin / CreateBeleg / LinkCategory / Commit
    end
    IM -->> CLI: results
    CLI ->> CLI: write CSV import log (also after Ctrl-C)
    CLI ->> CLI: exit code
```

## Key Invariants

- **Schema guard.** `belegmanager.Open` refuses a database whose `databaseVersion` is not
  `supportedDBVersion` or that lacks one of the `BmDoc_*` tables it checks. The schema belongs to
  BelegManager: Hermine writes rows the way the app does and never changes the schema.
- **Backup before writing.** `Store.Backup` runs `VACUUM INTO` before the first write; a failed
  backup aborts the run ([ADR 0003](adr/0003-vacuum-into-backups-with-opt-in-pruning.md)). Backup and
  CSV log are named with one run timestamp (`RunTimestampLayout`) and created exclusively, so they are
  never overwritten.
- **Single database user.** Up to `--concurrency` files are analyzed at a time, but a one-slot
  semaphore lets only one re-import lookup or transaction touch the database; waiting for it ends
  when the context is canceled ([ADR 0004](adr/0004-single-writer-and-per-document-transactions.md)).
- **One transaction per document.** `Begin` → `CreateBeleg` → `LinkCategory` → `Commit`, with a
  deferred `Rollback` that is a no-op after `Commit`. `Tx` removes the files it copied into the data
  directory on `Rollback`; all file writes go through an `os.Root` confined to the data directory.
- **Re-import detection** ([ADR 0005](adr/0005-content-hash-reimport-detection.md)).
  `FindImported` runs before the analysis and considers the non-deleted assets, oldest first, whose
  `name` or `internalPath` equals the file's base name and whose stored file has the same size and
  SHA-256:
  - one of them is linked to a Beleg (even a deleted one): the file is skipped;
  - otherwise the oldest is returned as unassigned, and `CreateBeleg` links the new Beleg to it,
    unless the transaction finds it linked in the meantime (an identical file earlier in the run);
  - else `CreateBeleg` copies the file and creates a new asset.
- **One invoice per file.** A file is one asset with one Beleg; further invoices fail with
  `ErrMultipleInvoices`.
- **Errors are logged once**, at a boundary: per file in `importer.processFile` (warning, the run
  continues), fatal ones by Cobra (`Error: …`). Lower layers wrap with `%w` and return
  ([ADR 0002](adr/0002-log-slog-instead-of-logrus.md)).
- **Exit codes** (`cli.Execute`, meanings in the README): `errImportFailures`, returned after the CSV
  log is written, maps to 2; every other error, including Ctrl-C, to 1.
- **Cancellation.** Ctrl-C cancels the root context: HTTP requests abort, a waiting import stops, the
  open transaction is rolled back. After a hard kill SQLite rolls back from its journal on the next
  open, but a file copied in that transaction may stay in the data directory without an asset.

## BelegManager Data Model (as Used)

| Table             | Meaning                         | Written by Hermine                                                                  |
|-------------------|---------------------------------|-------------------------------------------------------------------------------------|
| `BmDoc_Asset`     | a file in the data directory    | `name` = original file name, `internalPath` = name of the copy                      |
| `BmDoc_Beleg`     | a receipt                       | `name`, `number`, `amount`, `vat`, `comment`, `belegDate` (`YYYY-MM-DD`)            |
| `BmDoc_Kategorie` | a category                      | vendor and customer names; created on first use                                     |
| `BmDoc_LinkTable` | links `sourceUuid → targetUuid` | asset → Beleg and category → Beleg                                                  |

- The other column values (`docType`, sync flags, …) are in the insert queries in
  `internal/belegmanager/repository.go`.
- UUIDs are stored with braces: `{xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx}`.
- Timestamps (`docDate`, `timestampCreated`) are written in **local time** with a literal `Z`
  (`bmDocRFC3339Milli`); whether BelegManager does the same is not confirmed.
- `deleteState` ≠ 0 marks a row deleted in BelegManager: deleted assets are ignored, a deleted
  category with the wanted name is an error ("check in BelegManager").

## Not Supported

- Other schema versions; running while BelegManager is open (not detected).
- More than one invoice per file, non-invoice documents, other models, several VAT rates per invoice.
- Undo (restore the backup instead); moving or deleting source files; Entra ID authentication; an
  ORM or generated queries (the schema is not ours).
