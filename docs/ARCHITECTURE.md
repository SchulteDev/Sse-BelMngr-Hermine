# Architecture

Hermine is a single-binary Go CLI. A run analyzes local invoice files with Azure AI Document
Intelligence and writes the results into the SQLite database and data directory of the third-party
desktop app "SteuerSparErklärung BelegManager". User-visible behavior: [README](../README.md);
decisions: [ADRs](adr).

## Components

```mermaid
flowchart LR
    main["main.go<br/>signals, build info"] --> cli
    cli["internal/cli<br/>flags, config, exit codes"] --> importer
    cli --> docintel
    cli --> belegmanager
    importer["internal/importer<br/>run, worker pool, mapping, CSV log"] --> docintel
    importer --> belegmanager
    docintel["internal/docintel<br/>REST client, result types"] -->|HTTPS| azure[("Azure AI<br/>Document Intelligence")]
    belegmanager["internal/belegmanager<br/>store, backup, transactions"] -->|SQL| db[("BelegManager.db4")]
    belegmanager -->|copy files| datadir[["data directory"]]
```

| Package                 | Responsibility                                                                                    |
|-------------------------|---------------------------------------------------------------------------------------------------|
| `main`                  | Signal context (Ctrl-C, SIGTERM); build info from `-ldflags -X` or `debug.ReadBuildInfo`.         |
| `internal/cli`          | Cobra command, flags, environment and `.env`, default paths per OS, logger, glob, opening and closing the `Store`, exit codes. |
| `internal/docintel`     | REST client for the `prebuilt-invoice` model ([ADR 0001](adr/0001-raw-rest-client-for-document-intelligence.md)); decodes the result into a typed `Document` with the invoice fields as recognized. |
| `internal/belegmanager` | `Store`, safe for concurrent use: open, validate, backup, pruning, re-import lookup and the import of a Beleg with asset, categories and links in one transaction (file compensation); test helpers in `bmtest`. |
| `internal/importer`     | `Importer.Run`, a whole run: backup, pruning, import, CSV import log, outcome. Worker pool over an `Analyzer` (the Azure boundary) and the `Store`; document rules (invoices only, the first per file); invoice → `BelegData` mapping (formatting of names, categories and comment). |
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
    CLI ->> IM: Run(files)
    IM ->> BM: Backup (VACUUM INTO), PruneBackups
    par up to --concurrency files
        IM ->> BM: FindImported (skip the file if it has a Beleg)
        IM ->> DI: Analyze(file)
        DI -->> IM: AnalyzeResult
        IM ->> BM: Import (one transaction)
    end
    IM ->> IM: write CSV import log (also after Ctrl-C)
    IM -->> CLI: nil, ErrImportFailures or another error
    CLI ->> BM: Close
    CLI ->> CLI: exit code
```

## Key Invariants

- **Schema guard:** `belegmanager.Open` refuses another `databaseVersion` or a missing `BmDoc_*` table; rows are written the way BelegManager does, the schema is never changed.
- **Backup before writing:** `Importer.Run` starts with `VACUUM INTO`, a failed backup aborts the run; backup and CSV log share one run timestamp and are never overwritten ([ADR 0003](adr/0003-vacuum-into-backups-with-opt-in-pruning.md)).
- **Single database user:** many files are analyzed at a time, but the `Store` serializes its database access with a one-slot lock ([ADR 0004](adr/0004-single-writer-and-per-document-transactions.md)).
- **One transaction per document:** `Store.Import`; its rollback also removes the file copied in it, all file writes go through an `os.Root` on the data directory ([ADR 0004](adr/0004-single-writer-and-per-document-transactions.md)).
- **Re-import detection:** a non-deleted asset of the same name and SHA-256 with a Beleg (even a deleted one) skips the file; `Import` looks the file up again in its transaction and links the new Beleg to an unassigned one ([ADR 0005](adr/0005-content-hash-reimport-detection.md)).
- **One invoice per file:** further invoices fail with `errMultipleInvoices`.
- **Exit codes:** `importer.ErrImportFailures` (after the CSV log is written) maps to 2, every other error, Ctrl-C included, to 1.
- **Cancellation:** Ctrl-C cancels the root context and rolls back the open transaction; after a hard kill a copied file may remain without an asset.

## Logging

`log/slog` through `internal/logctx`; `--log-level` filters, `info` by default.

| Level   | Here                                                                                                   |
|---------|--------------------------------------------------------------------------------------------------------|
| `DEBUG` | steps within a file or run: database opened, file copied, analysis submitted and polled, commit       |
| `INFO`  | what a user follows by default: Beleg created, file skipped as imported, backup and CSV log written   |
| `WARN`  | the run goes on, something failed: file or document not imported (exit code 2), HTTP retry, cleanup |
| `ERROR` | never: an error that ends the run is returned to Cobra, which prints it once (exit code 1)            |

- An error is logged once, where it is handled: per file in `importer.processFile`, run-ending ones by
  Cobra. Lower layers wrap it with `%w` and do not log it.
- Enforced by `sloglint` and `forbidigo` in [`.golangci.yml`](../.golangci.yml).

## BelegManager Data Model (as Used)

| Table             | Meaning                         | Written by Hermine                                                                  |
|-------------------|---------------------------------|-------------------------------------------------------------------------------------|
| `BmDoc_Asset`     | a file in the data directory    | `name` = original file name, `internalPath` = name of the copy                      |
| `BmDoc_Beleg`     | a receipt                       | `name`, `number`, `amount`, `vat`, `comment`, `belegDate` (`YYYY-MM-DD`)            |
| `BmDoc_Kategorie` | a category                      | vendor and customer names; created on first use                                     |
| `BmDoc_LinkTable` | links `sourceUuid → targetUuid` | asset → Beleg and category → Beleg                                                  |

- The other column values (`docType`, sync flags, …) are in the insert queries in
  `internal/belegmanager/repository.go`.
- BelegManager can leave a category's `name` NULL. Hermine reads categories only by name or by the UUID
  it just wrote, never all of them, so such a row cannot reach a Go `string`.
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
