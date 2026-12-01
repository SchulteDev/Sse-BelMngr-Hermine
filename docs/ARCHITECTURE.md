# Architecture

Hermine is a single-binary Go CLI. One run analyzes local invoice files with Azure AI Document
Intelligence and writes the results into the SQLite database and data directory of the third-party
desktop app "SteuerSparErklärung BelegManager". User-facing behavior is described in the
[README](../README.md), the reasons behind key decisions in the [ADRs](adr).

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
| `main`                  | `signal.NotifyContext` (Ctrl-C, SIGTERM); build info from `-ldflags -X` or `debug.ReadBuildInfo`. |
| `internal/cli`          | Cobra root command, flags bound to `Config`, env vars and `.env` ([ADR 0007](adr/0007-configuration-without-viper.md)), default paths per OS, logger, `runImport`, exit codes. |
| `internal/docintel`     | Raw REST client for `prebuilt-invoice` (API `2024-11-30`) ([ADR 0001](adr/0001-raw-rest-client-for-document-intelligence.md)); result types and field accessors. |
| `internal/belegmanager` | `Store` (open, validate, backup, pruning, re-import lookup) and `Tx` (Beleg, asset, categories, links; file compensation). |
| `internal/importer`     | Worker pool over an `Analyzer` (the Azure boundary) and the `Store`; invoice → `BelegData` mapping; CSV import log. |
| `internal/logctx`       | Carries the `*slog.Logger` in the `context.Context`; defines the `TRACE` level.                   |

`docintel` and `belegmanager` do not know each other; `importer` connects them and is tested with a
fake `Analyzer` against a real `Store` on a copy of the empty fixture database. Only `main.go` stays
at the root so that `go install …@latest` works. All packages log through `logctx`.

## Run Sequence

```mermaid
sequenceDiagram
    participant CLI as cli
    participant BM as belegmanager.Store
    participant IM as importer
    participant DI as docintel.Client
    CLI ->> CLI: PreRunE: reject --config, load .env, apply env vars, validate
    CLI ->> CLI: glob files (stop with exit 0 if none)
    CLI ->> BM: Open (schema 22003, six BmDoc_* tables)
    CLI ->> BM: Backup (VACUUM INTO), PruneBackups
    CLI ->> IM: Run(files)
    par up to --concurrency files
        IM ->> BM: FindImported (skip the file if it has a Beleg)
        IM ->> DI: Analyze(file)
        DI -->> IM: AnalyzeResult
        IM ->> BM: Begin / CreateBeleg / LinkCategory / Commit
    end
    IM -->> CLI: results
    CLI ->> CLI: write _import-log-<timestamp>.csv
    CLI ->> CLI: exit code 2 if any document failed
```

## Key Invariants

- **Schema guard.** `belegmanager.Open` refuses any database without `databaseVersion` 22003 and
  the six `BmDoc_*` tables (`ErrUnsupportedDBVersion`, `ErrMissingTables`). The schema belongs to
  BelegManager; Hermine writes rows the way the app does and never changes the schema.
- **Backup before writing.** `Store.Backup` runs `VACUUM INTO` before the first write; a failed
  backup aborts the run. Pruning is opt-in ([ADR 0003](adr/0003-vacuum-into-backups-with-opt-in-pruning.md)).
- **Single writer.** Up to `--concurrency` files are analyzed at a time (`errgroup.SetLimit`), but a
  one-slot channel semaphore lets only one re-import lookup or import transaction touch the database;
  waiting for it ends when the context is canceled. The connection uses `busy_timeout` 5000 ms.
- **One transaction per document.** `Begin` → `CreateBeleg` → `LinkCategory` (customer,
  vendor) → `Commit`, with a deferred `Rollback` that is a no-op after `Commit`. `Tx` records the
  files it copied into the data directory and removes them on `Rollback`; all file writes go through
  an `os.Root` confined to the data directory ([ADR 0004](adr/0004-single-writer-and-per-document-transactions.md)).
- **Re-import detection** ([ADR 0005](adr/0005-content-hash-reimport-detection.md)).
  Before the analysis, `FindImported` hashes the file once and compares it with the non-deleted
  assets, oldest first, whose `name` or `internalPath` equals the file's base name and whose stored
  file has the same size and SHA-256. If one of them is linked to a Beleg (even a deleted one), the
  file is skipped. Otherwise `CreateBeleg` links a new Beleg to the oldest matching (unassigned)
  asset, or copies the file and creates asset, Beleg and link. The lookup is not repeated inside the
  transaction, so two identical files in one run (same name, e.g. in different folders) each get a
  Beleg.
- **One invoice per file.** A file is one asset with one Beleg (`ErrMultipleInvoices` for the rest).

## BelegManager Data Model (as Used)

| Table             | Meaning                         | Written by Hermine                                                                    |
|-------------------|---------------------------------|---------------------------------------------------------------------------------------|
| `BmDoc_Asset`     | a file in the data directory    | `name` = original file name, `internalPath` = name of the copy, `docType` 4           |
| `BmDoc_Beleg`     | a receipt                       | name, `number`, `amount`, `vat`, `comment`, `belegDate` (`YYYY-MM-DD`), `docType` 3   |
| `BmDoc_Kategorie` | a category                      | vendor and customer names, `docType` 1; created on first use                          |
| `BmDoc_LinkTable` | links `sourceUuid → targetUuid` | asset → Beleg and category → Beleg                                                    |

- UUIDs are stored with braces: `{xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx}`.
- Timestamps (`docDate`, `timestampCreated`) use the layout `2006-01-02T15:04:05.000Z`, written in
  **local time** with a literal `Z`; whether BelegManager does the same is not yet confirmed.
- `deleteState` ≠ 0 marks a row deleted in BelegManager: deleted assets are ignored, a deleted
  category with the wanted name is an error ("check in BelegManager").

## Error Handling and Logging

- Errors are wrapped with `%w` and **logged once at a boundary**: per file in
  `importer.processFile` (`WARN`, the run continues), fatal errors by Cobra (`Error: …` on stderr).
  Lower layers return errors without logging them ([ADR 0002](adr/0002-log-slog-instead-of-logrus.md)).
- Exit codes (`cli.Execute`): 0 success, 2 if documents failed (`errImportFailures`, returned after
  the CSV log is written), 1 for any other error including Ctrl-C.
- Sentinel errors: `belegmanager.ErrUnsupportedDBVersion`, `ErrMissingTables`;
  `importer.ErrNotAnInvoice`, `ErrNoDocument`, `ErrMultipleInvoices`; `docintel.ErrAnalysisFailed`,
  `ErrUnexpectedResponse`, `*docintel.HTTPError` (non-retryable 4xx).
- The Document Intelligence client retries transport errors, 408, 429 and 5xx with exponential
  backoff (1 s, capped at 30 s, up to 20 % jitter; `Retry-After` takes precedence). Each HTTP request
  has a 30 s timeout, the whole analysis of one document `--di-timeout`.
- Ctrl-C cancels the root context: HTTP requests abort, a waiting import stops, the open transaction
  is rolled back. After a hard kill SQLite rolls back from its journal on the next open, but a file
  copied in that transaction may stay in the data directory without an asset.

## Deliberately Not Supported

- Other schema versions than 22003; running while BelegManager is open (not detected).
- More than one invoice per file, non-invoice documents, other models; several VAT rates per invoice.
- Undo (restore the backup instead); moving or deleting source files; Azure SDK and Entra ID
  authentication; an ORM or generated queries (the schema is not ours).
