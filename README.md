[![CI](https://github.com/SchulteDev/Sse-BelMngr-Hermine/actions/workflows/ci.yml/badge.svg)](https://github.com/SchulteDev/Sse-BelMngr-Hermine/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/SchulteDev/Sse-BelMngr-Hermine)](https://github.com/SchulteDev/Sse-BelMngr-Hermine/releases/latest)
[![Quality Gate Status](https://sonarcloud.io/api/project_badges/measure?project=SchulteDev_Sse-BelMngr-Hermine&metric=alert_status)](https://sonarcloud.io/summary/new_code?id=SchulteDev_Sse-BelMngr-Hermine)
[![Conventional Commits](https://img.shields.io/badge/Conventional%20Commits-1.0.0-pink.svg)](https://conventionalcommits.org)
[![Renovate enabled](https://img.shields.io/badge/renovate-enabled-brightgreen.svg)](https://renovatebot.com/)

# SteuerSparErklärung BelegManager Invoice Importer "Hermine"

**Sse-BelMngr-Hermine** is a command-line tool that analyzes local invoices (PDF and images) with
[Azure® AI Document Intelligence](https://azure.microsoft.com/en-us/products/ai-services/ai-document-intelligence)
and imports them as Belege into the BelegManager of [SteuerSparErklärung®](https://www.steuertipps.de):
the file is attached, vendor and customer become categories.

```mermaid
sequenceDiagram
    participant User
    participant Hermine as Sse-BelMngr-Hermine
    participant AzureAI as Azure® AI Document Intelligence
    participant BelegManager as Sse® BelegManager
    User ->> Hermine: Run for local invoice files
    Hermine ->> AzureAI: Analyze files
    AzureAI ->> Hermine: Return invoice data
    Hermine ->> BelegManager: Create Belege
```

## Installation

You need:

- **SteuerSparErklärung BelegManager** with database schema version 22003 (Hermine refuses any
  other version).
- An **Azure AI Document Intelligence resource** and its endpoint and key, see
  [Use Document Intelligence models](https://learn.microsoft.com/en-us/azure/ai-services/document-intelligence/how-to-guides/use-sdk-rest-api?view=doc-intel-4.0.0&tabs=windows&pivots=programming-language-rest-api#set-your-environment-variables).
  The free tier (F0) works; keep `--concurrency` low, it allows only few requests per second.

Download the archive for your system from the
[GitHub releases](https://github.com/SchulteDev/Sse-BelMngr-Hermine/releases) (releases up to v0.1.3
contain source code only):

- **Windows**: extract `Sse-BelMngr-Hermine_<version>_windows_amd64.zip`, e.g. to
  `%LOCALAPPDATA%\Programs\Sse-BelMngr-Hermine`. The binary is not code-signed; if Windows blocks it,
  run `Unblock-File .\Sse-BelMngr-Hermine.exe`.
- **Linux/macOS**: extract `Sse-BelMngr-Hermine_<version>_<os>_<arch>.tar.gz` and put
  `Sse-BelMngr-Hermine` on your `PATH`. The macOS binary is not notarized; if Gatekeeper refuses it,
  run `xattr -d com.apple.quarantine Sse-BelMngr-Hermine`.
- **Verify the download** with the checksum file and the build provenance:
  ```shell
  sha256sum --ignore-missing -c Sse-BelMngr-Hermine_<version>_checksums.txt
  gh attestation verify Sse-BelMngr-Hermine_<version>_linux_amd64.tar.gz --repo SchulteDev/Sse-BelMngr-Hermine
  ```
- **With Go**: `go install github.com/SchulteDev/Sse-BelMngr-Hermine@latest`

## Quick Start

> [!IMPORTANT]
> Close BelegManager before running Hermine. Hermine does not detect a running BelegManager, and
> both writing to the database at the same time is not supported.

**Windows**

1. Put the invoices into `Documents\BelegManager-Import` (subfolders are fine; a Documents folder
   redirected to OneDrive is used, too).
2. In the folder you run Hermine from, create a file `.env` (e.g. with Notepad):

   ```dotenv
   DI_ENDPOINT=https://<your-resource>.cognitiveservices.azure.com/
   DI_KEY=<your-azure-ai-key>
   ```

   Save it as UTF-8 **without** BOM (Notepad's default) or ANSI; files written with `>` or
   `Out-File` in Windows PowerShell 5.1 are UTF-16 and cannot be read.
3. Close BelegManager and run `.\Sse-BelMngr-Hermine.exe` in PowerShell from that folder.
4. Open BelegManager and check the new Belege. The [CSV import log](#csv-import-log) is in
   `Documents\BelegManager-Daten`.

To import from somewhere else, pass a glob pattern:
`.\Sse-BelMngr-Hermine.exe -f "$env:USERPROFILE\Downloads\Rechnungen\**\*.{pdf,PDF}"`.

**Linux** (the default directories are below your XDG documents directory, e.g. `~/Dokumente`),
with a `.env` file as above (`chmod 600 .env`):

```console
$ Sse-BelMngr-Hermine --files-to-import-glob "$HOME/Dokumente/Rechnungen/**/*.{pdf,PDF}"
time=09:55:20 level=INFO msg="Backed up BelegManager database" backup_file=/home/max/Dokumente/BelegManager-Daten/BelegManager-schultedevbackup-20261201095520.417.db4
time=09:55:23 level=INFO msg="New Beleg created" file=/home/max/Dokumente/Rechnungen/cafe1.pdf document=1 beleg_id=123 beleg_name="Caffè from Bar Centrale to Max Mustermann"
```

## Configuration

Every flag can also be set with an environment variable named like the flag, upper-cased and with
`-` replaced by `_`. `<Documents>` is the Documents known folder on Windows; on Linux and macOS it
is `XDG_DOCUMENTS_DIR` or the entry in `user-dirs.dirs`, else `~/Documents`. `--help` shows the
resolved paths.

| Flag (short)                        | Environment variable           | Default                                         | Description                                                            |
|-------------------------------------|--------------------------------|-------------------------------------------------|------------------------------------------------------------------------|
| `--di-endpoint`                     | `DI_ENDPOINT`                  | *required*                                      | Azure AI Document Intelligence endpoint                                |
| `--di-key`                          | `DI_KEY`                       | *required*                                      | Azure AI Document Intelligence key (prefer `DI_KEY`, see [SECURITY.md](SECURITY.md#security-notes-for-users)) |
| `--files-to-import-glob` (`-f`)     | `FILES_TO_IMPORT_GLOB`         | `<Documents>/BelegManager-Import/**/*.{jpg,JPG,jpeg,JPEG,pdf,PDF,png,PNG,tif,TIF,tiff,TIFF}` | Files to import; `**` matches subdirectories, matching is case-sensitive |
| `--beleg-manager-data-directory`    | `BELEG_MANAGER_DATA_DIRECTORY` | `<Documents>/BelegManager-Daten`                | Directory containing `BelegManager.db4`                                |
| `--concurrency`                     | `CONCURRENCY`                  | `2`                                             | Maximum number of documents analyzed concurrently                      |
| `--di-timeout`                      | `DI_TIMEOUT`                   | `5m`                                            | Maximum duration for analyzing one document, e.g. `90s`, `10m`         |
| `--keep-backups`                    | `KEEP_BACKUPS`                 | `0`                                             | Number of database backups to keep, older ones are deleted (`0` keeps all) |
| `--log-level` (`-l`)                | `LOG_LEVEL`                    | `info`                                          | `debug`, `info`, `warn` or `error` (case-insensitive)                  |
| `--version` (`-v`), `--help` (`-h`) |                                |                                                 | Print the version, or the help                                         |

- **Precedence:** flag > environment variable > default. An empty variable counts as not set.
  Generic names such as `LOG_LEVEL` take effect even if they were set for other tools.
- **Invalid values:** an invalid number, duration, endpoint URL or log level (e.g.
  `CONCURRENCY=many`) is an error.
- **`.env` file:** settings in a `.env` file in the **current working directory** are loaded on
  every run; variables already set in the environment win. There is no other config file.

```dotenv
DI_ENDPOINT=https://<your-resource>.cognitiveservices.azure.com/
DI_KEY=<your-key>
FILES_TO_IMPORT_GLOB=C:/Users/<you>/Documents/Rechnungen/**/*.{pdf,PDF}
KEEP_BACKUPS=20
```

## What a Run Does

1. Checks the configuration and that `BelegManager.db4` exists in the data directory.
2. Finds the files matching `--files-to-import-glob`; if there are none, it stops here (exit code 0).
3. Checks the database schema; any other version than 22003 is refused.
4. Backs up the database next to it, e.g. `BelegManager-schultedevbackup-20261201095520.417.db4`.
   With `--keep-backups N` (N > 0) only the N newest backups are kept.
5. Skips files that were already imported unchanged (see [Re-Imports](#re-imports)), without
   calling Azure.
6. Analyzes the other files, at most `--concurrency` at a time. Temporary failures (network,
   throttling, server errors) are retried, each with a warning, until `--di-timeout` for that file
   is reached.
7. Imports each invoice in its own transaction. If it fails, it is rolled back, including the file
   copied into the data directory; the other files continue.
8. Writes the [CSV import log](#csv-import-log) into the data directory.

- Backup and CSV log of a run carry the same timestamp (with milliseconds); an existing file is never
  overwritten.
- Source files are neither moved nor deleted.
- **Ctrl-C** aborts running Azure requests, rolls back the open transaction, still writes the CSV
  log and exits with code 1. A second Ctrl-C terminates immediately.

### What Gets Imported

| BelegManager         | Source                                                                                                    |
|----------------------|-----------------------------------------------------------------------------------------------------------|
| Beleg name           | A single non-empty item description (up to 40 characters) or `Invoice <number>`, followed by `from <vendor>` and `to <customer>` when present |
| Number, date, amount | `InvoiceId`, `InvoiceDate`, `InvoiceTotal`                                                                |
| VAT rate             | the rate of `TaxDetails` if there is exactly one, otherwise empty                                         |
| Comment              | the line items and the confidence of `InvoiceTotal`                                                       |
| Categories           | Vendor and customer names, with non-empty lines joined by a comma and space as in the Beleg name. Empty names are skipped. |
| Document (asset)     | the file, copied into the data directory; if the name is taken, with a `_<yyyyMMddHHmmss>` suffix (then `_2`, `_3`, …) |

A file becomes one document with one Beleg. Of a file with several invoices only the first is
imported, the others are reported as errors; split the file and import the parts. Documents that
are not invoices are reported as errors, too.

### Re-Imports

A file counts as already imported if a non-deleted BelegManager document with the same file name
(original or stored name) has the same content (SHA-256). Then:

- if such a document has a Beleg (even one deleted in BelegManager), the file is **skipped** before
  the analysis: no Azure costs, and changes made in BelegManager are kept;
- otherwise (e.g. a document added in BelegManager but not assigned) the file is analyzed and the
  new Beleg is linked to that document.

A file with the same name but different content, or the same content under another name, is
imported as a new document and Beleg. Identical files (same name and content, e.g. in different
folders) in one run: a file checked after its twin was imported is skipped; files checked before
that each get their own document and Beleg.

### CSV Import Log

The run's log, e.g. `_import-log-20261201095520.417.csv`, has one row per analyzed document, or per
file if it was skipped or its analysis failed:

```csv
OriginalPath,BelegID,BelegName,BelegDate,InvoiceTotal,InvoiceTotalConfidence,VatRate,Status,Error
C:\Users\<you>\Documents\BelegManager-Import\cafe1.pdf,123,Caffè from Bar Centrale to Max Mustermann,2026-08-08,12.00,0.84,7.00,imported,
C:\Users\<you>\Documents\BelegManager-Import\cafe2.pdf,77,Caffè from Bar Centrale to Max Mustermann,2026-08-09,8.50,,,skipped,
C:\Users\<you>\Documents\BelegManager-Import\scan.png,,,,,,,failed,no document recognized
```

`Status` is `imported`, `skipped` (already imported unchanged) or `failed`; `Error` holds the reason,
which is also logged as a warning. Text that a spreadsheet would run as a formula (starting with `=`,
`+`, `-` or `@`) gets a leading `'`.

## Exit Codes and Troubleshooting

| Exit code | Meaning                                                                                          |
|-----------|--------------------------------------------------------------------------------------------------|
| 0         | Every file was imported or skipped as already imported, or there were no files                   |
| 1         | The run did not start or was interrupted (configuration, database, backup, Ctrl-C); see `Error:` |
| 2         | The run completed, but documents failed (analysis, not an invoice, further invoices, database)   |

- **Exit code 2**: check the warnings and the `Status`/`Error` columns of the CSV log. A wrong key
  (HTTP 401), an unknown host or an untrusted certificate fails every file at once; an unreachable
  endpoint is retried until `--di-timeout`, and the error names the last attempt's failure.
- **Undo a run**: close BelegManager, replace `BelegManager.db4` with the backup taken at the start
  of the run and remove the files the run copied into the data directory.
- **Anything else**: open an [issue](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues)
  (without real invoices or keys). Security issues: see [SECURITY.md](SECURITY.md).

## Documentation

- [CONTRIBUTING.md](CONTRIBUTING.md): setup, commands, tests and test data, quality gates,
  engineering philosophy, commits and releases
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md): packages, run sequence, invariants, logging,
  BelegManager data model
- [GLOSSARY.md](GLOSSARY.md): domain terms (Beleg, asset, import, …) and the words to avoid
- [docs/adr](docs/adr): design decisions and their reasons
- [docs/agents](docs/agents): issue tracker, triage labels and domain-doc rules for agent skills
- [SECURITY.md](SECURITY.md): supported versions, reporting a vulnerability, notes for users
- [CLAUDE.md](CLAUDE.md): rules for Claude Code sessions
- [TRADEMARK.md](TRADEMARK.md): use of the name Schulte development
- [CHANGELOG.md](CHANGELOG.md): release history (generated)

## Disclaimer

This software is in the test phase. No further liability is assumed. Use at your own risk.

Hermine is an independent project and not affiliated with or endorsed by the makers of
SteuerSparErklärung® or by Microsoft®. Azure® is a trademark of Microsoft Corporation;
SteuerSparErklärung® and Harry Potter® are trademarks of their respective owners. For the use of the
name Schulte development see [TRADEMARK.md](TRADEMARK.md). The name "Hermine" is inspired by
[Hermione Granger](https://en.wikipedia.org/wiki/Hermione_Granger) from the Harry Potter® series.
