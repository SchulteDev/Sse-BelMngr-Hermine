# Architecture

Hermine is a single-binary Go CLI. One run analyzes local invoice files with Azure AI Document
Intelligence and writes the results into the SQLite database and data directory of the third-party
desktop app "SteuerSparErklärung BelegManager". User-facing behavior is described in the
[README](../README.md); the reasons behind key decisions are in the [ADRs](adr).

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
    cli -.-> logctx["internal/logctx"]
    importer -.-> logctx
    docintel -.-> logctx
    belegmanager -.-> logctx
```

| Package                 | Responsibility                                                                                                   |
|-------------------------|------------------------------------------------------------------------------------------------------------------|
| `main`                  | `signal.NotifyContext` for Ctrl-C/SIGTERM, build information set by GoReleaser (`-ldflags -X`) or `debug.ReadBuildInfo`. |
| `internal/cli`          | Cobra root command, flags bound to a `Config` struct, env vars applied to unset flags ([ADR 0007](adr/0007-configuration-without-viper.md)), `.env`, default paths per OS, logger, `runImport`. |
| `internal/docintel`     | Client for the `prebuilt-invoice` model (REST API `2024-11-30`): upload, polling, retries; result types and field accessors. |
| `internal/belegmanager` | `Store` (open, validate, `VACUUM INTO` backup, pruning) and `Tx` (create/update Beleg, asset, categories, links; file compensation). |
| `internal/importer`     | Orchestration of an `Analyzer` (the Azure boundary) and the `belegmanager.Store`; mapping of an invoice to `BelegData`; CSV import log. |
| `internal/logctx`       | Carries the `*slog.Logger` with per-file attributes in the `context.Context`; defines the `TRACE` level.         |

`docintel` and `belegmanager` do not know each other; `importer` connects them and is tested with
a fake `Analyzer` against a real store on a copy of the empty fixture database. Everything is under
`internal/`; only `main.go` stays at the root so that `go install …@latest` works.

## Run Sequence

```mermaid
sequenceDiagram
    participant CLI as cli
    participant BM as belegmanager.Store
    participant IM as importer
    participant DI as docintel.Client
    CLI ->> CLI: load .env, resolve config, validate
    CLI ->> CLI: glob files (stop if none)
    CLI ->> BM: Open (schema 22003, required tables)
    CLI ->> BM: Backup (VACUUM INTO), PruneBackups
    CLI ->> IM: Run(files)
    par up to --concurrency files
        IM ->> BM: FindImportedBeleg(file) (one at a time, skip the file if found)
        IM ->> DI: Analyze(file)
        DI -->> IM: AnalyzeResult
        IM ->> BM: Begin / CreateOrUpdateBeleg / LinkCategory / Commit (one writer at a time)
    end
    IM -->> CLI: results
    CLI ->> CLI: write _import-log-<timestamp>.csv
    CLI ->> CLI: exit code 2 if any document failed
```

1. `PreRunE` rejects the removed `--config`, loads `.env`, applies env vars to all flags not given
   on the command line (flag > env > default) and validates values and the database path.
2. `runImport` globs the input files (doublestar, `**` and `{a,b}`); no files → exit 0 without
   opening the database.
3. `belegmanager.Open` checks `Property.databaseVersion = 22003` and the six `BmDoc_*` tables
   (`Asset`, `Beleg`, `Kategorie`, `LinkTable`, `Person`, `Steuerfall`), else fails with
   `ErrUnsupportedDBVersion` / `ErrMissingTables`.
4. `Store.Backup` writes `BelegManager-schultedevbackup-<yyyyMMddHHmmss>.db4` via `VACUUM INTO`;
   `PruneBackups` deletes the oldest ones only if `--keep-backups` > 0.
5. `importer.Run` processes the files in an `errgroup` limited to `--concurrency`; a file already
   imported unchanged is skipped (`Result.Skipped`), every other file is analyzed, then each of its
   documents is imported (see below).
6. The CSV log is written to the data directory, also after Ctrl-C, with a `Status`
   (`imported`/`skipped`/`failed`) and an `Error` column.
7. If any result has an error, `runImport` returns an error wrapping `errImportFailures` and
   `Execute` exits with code 2 (Ctrl-C and other errors: 1).

## Document Intelligence Client

- `POST {endpoint}/documentintelligence/documentModels/prebuilt-invoice:analyze?api-version=2024-11-30`
  with the file streamed as `application/octet-stream`, key in `Ocp-Apim-Subscription-Key`;
  expects `202` and an `Operation-Location` header, then polls that URL until `succeeded`,
  `failed` or `canceled`.
- Transport errors, 408, 429 and 5xx are retried for both requests: exponential backoff from 1 s,
  capped at 30 s, plus up to 20 % jitter; a `Retry-After` header (seconds or HTTP date) takes
  precedence. Other 4xx return `*docintel.HTTPError` immediately.
- Each HTTP request has a 30 s timeout; the whole analysis of one document is bounded by
  `--di-timeout`. The file is reopened for every retry.

## BelegManager Data Model (as Used)

The schema belongs to BelegManager; Hermine writes rows the way the app does and never changes the
schema. Only these tables are written:

| Table             | Meaning                         | Written by Hermine                                                                                   |
|-------------------|---------------------------------|------------------------------------------------------------------------------------------------------|
| `BmDoc_Asset`     | a file in the data directory    | `name` = original file name, `internalPath` = name of the copy in the data directory, `docType` 4    |
| `BmDoc_Beleg`     | a receipt                       | name, `number`, `amount`, `vat`, `comment`, `belegDate` (`YYYY-MM-DD`), `docType` 3                  |
| `BmDoc_Kategorie` | a category                      | vendor and customer names, `docType` 1; created on first use                                         |
| `BmDoc_LinkTable` | links `sourceUuid → targetUuid` | asset → Beleg and category → Beleg                                                                   |

- UUIDs are stored with braces: `{xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx}`.
- Timestamps (`docDate`, `timestampCreated`) use the Go layout `2006-01-02T15:04:05.000Z`. They
  are written in **local time** with a literal `Z`; whether BelegManager does the same is not yet
  confirmed (see the audit status).
- `deleteState` ≠ 0 marks a row deleted in BelegManager; deleted assets are ignored, a deleted
  category with the wanted name is an error ("check in BelegManager").
- Copied files keep their name; if it is taken, `_<yyyyMMddHHmmss>` is inserted before the
  extension. All writes into the data directory go through an `os.Root`, so they cannot escape it.

**Re-import detection** (`findImportedAsset`, used by `Store.FindImportedBeleg` and
`Tx.CreateOrUpdateBeleg`): assets whose `name` or `internalPath` equals the file's base name are
checked oldest first; a non-deleted one whose stored file has the same size and SHA-256 as the file
to import is "the same file". Before the analysis, `FindImportedBeleg` returns its linked Beleg
(also if that Beleg is marked deleted) and the file is skipped. If the asset has no Beleg, the file
is analyzed and `CreateOrUpdateBeleg` creates and links one; it still updates a linked Beleg as a
fallback (e.g. a file listed twice in one run). Otherwise the file is copied and a new asset, Beleg
and link are created. A file is one asset, so only the first invoice of a multi-invoice file is imported
(`ErrMultipleInvoices` for the rest).

## Transactions and Concurrency

- **Analysis is concurrent, database access is not.** Up to `--concurrency` files are in flight; a
  one-slot channel semaphore lets only one re-import lookup or import transaction run at a time
  (SQLite has a single writer). Waiting for it ends when the context is canceled.
- **One transaction per document.** `Begin` → `CreateOrUpdateBeleg` → `LinkCategory` (vendor,
  customer) → `Commit`. `Rollback` is deferred and is a no-op after `Commit`.
- **File compensation.** `Tx` records every file it copied into the data directory; `Rollback`
  removes them again, so a failed document leaves neither rows nor files behind.
- **Cancellation.** Ctrl-C cancels the root context: HTTP requests abort, a waiting import stops,
  the open transaction is rolled back. A second Ctrl-C kills the process; SQLite then rolls back the
  open transaction from its journal on the next open, but a file copied in that transaction may stay
  in the data directory without an asset.
- **Locking.** The database is opened with `busy_timeout` 5000 ms. A running BelegManager is not
  detected; users must close it.

## Error Handling and Logging

- Errors are wrapped with `%w` and **logged once at a boundary**: per file in
  `importer.processFile` (`WARN`, the run continues), and for fatal errors by Cobra, which prints
  `Error: …` to stderr. Lower layers return errors without logging them.
- Exit codes (`cli.Execute`): 0 success, 2 if documents failed (`errImportFailures`, returned after
  the CSV log is written), 1 for any other error including Ctrl-C.
- Sentinel errors for callers and tests: `belegmanager.ErrUnsupportedDBVersion`,
  `ErrMissingTables`; `importer.ErrNotAnInvoice`, `ErrNoDocument`, `ErrMultipleInvoices`;
  `docintel.ErrAnalysisFailed`, `ErrUnexpectedResponse`, `*docintel.HTTPError`.
- Logging uses `log/slog` with a text handler on stdout (time of day only). The logger travels in
  the context (`logctx`) and carries `file` and `document` attributes. `--log-level` accepts the
  old logrus names; `trace` maps to a level below `debug`, `fatal`/`panic` to `error`.
- No panics for user errors; per-file failures appear in the CSV log with `Status` `failed`, the
  error message and empty Beleg columns.

## Deliberately Not Supported

- Other BelegManager schema versions than 22003, and running while BelegManager is open.
- More than one invoice per file, non-invoice documents, custom or other prebuilt models.
- Several VAT rates on one invoice (the VAT rate stays empty).
- Undo: restore the backup instead. Source files are never moved or deleted.
- Azure SDK and Entra ID authentication: key authentication over REST only ([ADR 0001](adr/0001-raw-rest-client-for-document-intelligence.md)).
- An ORM or generated queries: the schema belongs to BelegManager, about 15 hand-written queries
  suffice.
