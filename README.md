[![Conventional Commits](https://img.shields.io/badge/Conventional%20Commits-1.0.0-pink.svg)](https://conventionalcommits.org)
[![Conventional Changelog](https://img.shields.io/badge/%20%20%F0%9F%93%A6%F0%9F%9A%80-conventional--changelog-e10079.svg?style=flat)](https://github.com/conventional-changelog/conventional-changelog)
[![Renovate enabled](https://img.shields.io/badge/renovate-enabled-brightgreen.svg)](https://renovatebot.com/)
[![CI](https://github.com/SchulteDev/Sse-BelMngr-Hermine/actions/workflows/ci.yml/badge.svg)](https://github.com/SchulteDev/Sse-BelMngr-Hermine/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/SchulteDev/Sse-BelMngr-Hermine)](https://github.com/SchulteDev/Sse-BelMngr-Hermine/releases/latest)
[![Quality Gate Status](https://sonarcloud.io/api/project_badges/measure?project=SchulteDev_Sse-BelMngr-Hermine&metric=alert_status)](https://sonarcloud.io/summary/new_code?id=SchulteDev_Sse-BelMngr-Hermine)
[![Maintainability Rating](https://sonarcloud.io/api/project_badges/measure?project=SchulteDev_Sse-BelMngr-Hermine&metric=sqale_rating)](https://sonarcloud.io/summary/new_code?id=SchulteDev_Sse-BelMngr-Hermine)

# SteuerSparErklärung BelegManager Invoice Importer "Hermine"

**Sse-BelMngr-Hermine** is a command-line tool that analyzes local invoices (PDF and images) with
[Azure® AI Document Intelligence](https://azure.microsoft.com/en-us/products/ai-services/ai-document-intelligence)
and imports the extracted data into the BelegManager of
[SteuerSparErklärung®](https://www.steuertipps.de).

```mermaid
sequenceDiagram
    participant User as 👤 User
    participant Hermine as 🪄 Sse-BelMngr-Hermine 🪄
    participant AzureAI as Azure® AI Document Intelligence
    participant BelegManager as Sse® BelegManager
    User ->> Hermine: Run for specific local documents
    Hermine ->> AzureAI: Analyze documents
    AzureAI ->> Hermine: Return analyzed data
    Hermine ->> BelegManager: Import documents
```

# Table Of Contents

* [🚀 Key Features](#-key-features)
* [🛠️ Installation](#%EF%B8%8F-installation)
* [🌟 Usage](#-usage)
    * [Quickstart on Windows](#quickstart-on-windows)
    * [Quickstart on Linux](#quickstart-on-linux)
* [⚙️ Configuration](#%EF%B8%8F-configuration)
* [🎯 What a Run Does](#-what-a-run-does)
    * [What Gets Imported](#what-gets-imported)
    * [Re-Imports](#re-imports)
    * [CSV Import Log](#csv-import-log)
* [🛡️ Exit Codes and Troubleshooting](#%EF%B8%8F-exit-codes-and-troubleshooting)
* [🔒 Security](#-security)
* [📜 Disclaimer](#-disclaimer)
* [💬 Feedback](#-feedback)
* [🎨 Project Name Inspiration](#-project-name-inspiration)

## 🚀 Key Features

- **Invoices to Belege**: `jpg`, `pdf`, `png`, `tif` and `tiff` files are analyzed with the
  `prebuilt-invoice` model; each invoice becomes a Beleg with the file attached and vendor and
  customer as categories.
- **Safe by default**: schema check, a backup before every run, one transaction per document.
- **Re-import aware**: files already imported unchanged are skipped without calling Azure.
- **CSV import log** with one row per document.

## 🛠️ Installation

You need **SteuerSparErklärung BelegManager** (database schema version 22003; Hermine refuses any
other version) and an **Azure AI Document Intelligence resource** with its endpoint and key, see
[Use Document Intelligence models](https://learn.microsoft.com/en-us/azure/ai-services/document-intelligence/how-to-guides/use-sdk-rest-api?view=doc-intel-4.0.0&tabs=windows&pivots=programming-language-rest-api#set-your-environment-variables).
The free tier (F0) works; keep `--concurrency` low because it allows only few requests per second.

**Release binaries** for Windows, Linux and macOS (`amd64`, `arm64`) are attached to the
[GitHub releases](https://github.com/SchulteDev/Sse-BelMngr-Hermine/releases); releases up to v0.1.3
ship source code only.

- **Windows**: extract `Sse-BelMngr-Hermine_<version>_windows_amd64.zip` (or `_arm64`), e.g. to
  `%LOCALAPPDATA%\Programs\Sse-BelMngr-Hermine`. The binaries are not code-signed; if Windows blocks
  the file, run `Unblock-File .\Sse-BelMngr-Hermine.exe`.
- **Linux/macOS**: `tar -xzf Sse-BelMngr-Hermine_<version>_linux_amd64.tar.gz` (or `darwin_arm64`
  etc.) and copy `Sse-BelMngr-Hermine` into your `PATH`. The macOS binaries are not notarized; if
  Gatekeeper refuses them, run `xattr -d com.apple.quarantine Sse-BelMngr-Hermine`.
- **Verify a download** with the checksum file and the build provenance (SBOMs are attached, too):
  ```shell
  sha256sum --ignore-missing -c Sse-BelMngr-Hermine_<version>_checksums.txt
  gh attestation verify Sse-BelMngr-Hermine_<version>_linux_amd64.tar.gz --repo SchulteDev/Sse-BelMngr-Hermine
  ```
- **With Go** (the version from [`go.mod`](go.mod); `GOTOOLCHAIN=auto` downloads it):
  `go install github.com/SchulteDev/Sse-BelMngr-Hermine@latest`

## 🌟 Usage

> [!IMPORTANT]
> Close BelegManager before running Hermine. A running BelegManager is not detected, and both
> writing to the database at the same time is not supported.

### Quickstart on Windows

1. Put the invoices into `Documents\BelegManager-Import` (subfolders are fine). Hermine uses your
   Documents folder, also when it is redirected to OneDrive.
2. In the folder you run Hermine from, create a file named `.env` (e.g. with Notepad) containing:

   ```dotenv
   DI_ENDPOINT=https://<your-resource>.cognitiveservices.azure.com/
   DI_KEY=<your-azure-ai-key>
   ```

   Save it as UTF-8 **without** BOM (Notepad's default) or ANSI. Files written with `>` or
   `Out-File` in Windows PowerShell 5.1 are UTF-16 and cannot be read.
3. Close BelegManager and run `.\Sse-BelMngr-Hermine.exe` in PowerShell from that folder.
4. Open BelegManager and check the new Belege. The import log `_import-log-<timestamp>.csv` is in
   `Documents\BelegManager-Daten`.

To import from somewhere else, pass a glob pattern, e.g.
`.\Sse-BelMngr-Hermine.exe -f "$env:USERPROFILE\Downloads\Rechnungen\**\*.{pdf,PDF}"`.

### Quickstart on Linux

The default directories are below your XDG documents directory (e.g. `~/Dokumente` on a German
desktop, otherwise usually `~/Documents`). With a `.env` file as above (`chmod 600 .env`):

```console
$ Sse-BelMngr-Hermine --files-to-import-glob "$HOME/Dokumente/Rechnungen/**/*.{pdf,PDF}"
time=09:55:20 level=INFO msg="Backed up BelegManager database" backup_file=/home/max/Dokumente/BelegManager-Daten/BelegManager-schultedevbackup-20261201095520.417.db4
time=09:55:23 level=INFO msg="New Beleg created" file=/home/max/Dokumente/Rechnungen/cafe1.pdf document=1 beleg_id=123 beleg_name="Caffè from Bar Centrale to Max Mustermann"
```

## ⚙️ Configuration

Every flag can also be set with an environment variable named like the flag, upper-cased and with
`-` replaced by `_`. `<Documents>` is your documents folder: the Documents known folder on Windows,
the XDG documents directory on Linux, `~/Documents` on macOS; `--help` shows the resolved paths.

| Flag (short)                     | Environment variable           | Default                                         | Description                                                            |
|----------------------------------|--------------------------------|-------------------------------------------------|------------------------------------------------------------------------|
| `--di-endpoint`                  | `DI_ENDPOINT`                  | *required*                                      | Azure AI Document Intelligence endpoint                                |
| `--di-key`                       | `DI_KEY`                       | *required*                                      | Azure AI Document Intelligence key (prefer `DI_KEY`, see [Security](#-security)) |
| `--files-to-import-glob` (`-f`)  | `FILES_TO_IMPORT_GLOB`         | `<Documents>/BelegManager-Import/**/*.{jpg,JPG,pdf,PDF,png,PNG,tif,TIF,tiff,TIFF}` | Files to import; `**` matches subdirectories, matching is case-sensitive |
| `--beleg-manager-data-directory` | `BELEG_MANAGER_DATA_DIRECTORY` | `<Documents>/BelegManager-Daten`                | Directory containing `BelegManager.db4`                                |
| `--concurrency`                  | `CONCURRENCY`                  | `2`                                             | Maximum number of documents analyzed concurrently                      |
| `--di-timeout`                   | `DI_TIMEOUT`                   | `5m`                                            | Maximum duration for analyzing one document, e.g. `90s`, `10m`         |
| `--keep-backups`                 | `KEEP_BACKUPS`                 | `0`                                             | Number of database backups to keep, older ones are deleted (`0` keeps all) |
| `--log-level` (`-l`)             | `LOG_LEVEL`                    | `info`                                          | `trace`, `debug`, `info`, `warn`, `error` (`fatal`, `panic` act as `error`) |
| `--version` (`-v`), `--help` (`-h`) |                             |                                                 | Print the version, or the help including the resolved default paths    |

**Precedence:** flag > environment variable > default. Generic names such as `LOG_LEVEL` also take
effect if they were set for other tools. An empty variable counts as not set; an invalid number or
duration (e.g. `CONCURRENCY=many`) is an error, an unknown log level falls back to `info`.

**.env file:** to keep settings across runs, put them into a `.env` file in the **current working
directory**; variables already set in the environment win over it. Restrict access to the file, it
contains the key. (The former `--config` option was removed; move its settings into `.env`.)

```dotenv
DI_ENDPOINT=https://<your-resource>.cognitiveservices.azure.com/
DI_KEY=<your-key>
FILES_TO_IMPORT_GLOB=C:/Users/<you>/Documents/Rechnungen/**/*.{pdf,PDF}
KEEP_BACKUPS=20
```

## 🎯 What a Run Does

1. Finds the files matching `--files-to-import-glob`; if there are none, it stops here.
2. Checks the database (schema version 22003 and the required tables), otherwise refuses to run.
3. Backs up the database to `BelegManager-schultedevbackup-<yyyyMMddHHmmss.SSS>.db4` next to it; with
   `--keep-backups N` (N > 0) only the N newest backups are kept.
4. Skips files that were already imported unchanged (see [Re-Imports](#re-imports)).
5. Analyzes the other files, at most `--concurrency` at a time. Network errors and HTTP 408, 429 and
   5xx are retried with backoff (honoring `Retry-After`) until `--di-timeout` for that file is reached.
6. Imports each invoice in its own transaction; on failure it is rolled back, including the file
   copied into the data directory, and the other files continue.
7. Writes the [CSV import log](#csv-import-log) into the data directory.

Source files are neither moved nor deleted; the next run skips them. **Ctrl-C** aborts running
Azure requests, rolls back the open transaction, still writes the CSV log and exits with code 1; a
second Ctrl-C terminates immediately.

### What Gets Imported

| BelegManager     | Source                                                                                                    |
|------------------|-----------------------------------------------------------------------------------------------------------|
| Beleg name       | `<item> from <vendor> to <customer>` for a single line item (item cut to 40 characters), otherwise `Invoice <number> from <vendor> to <customer>` |
| Number, date, amount | `InvoiceId`, `InvoiceDate`, `InvoiceTotal`                                                            |
| VAT rate         | the rate of `TaxDetails` if there is exactly one, otherwise empty                                         |
| Comment          | the line items and the confidence of `InvoiceTotal`                                                       |
| Categories       | vendor name and customer name (created if missing, skipped if empty)                                      |
| Document (asset) | the file, copied into the data directory; if the name is taken, with a `_<yyyyMMddHHmmss>` suffix         |

A file is one document in BelegManager with one Beleg: of a file with several invoices only the first
is imported and the others are reported as errors (the next run skips the file, so split it and
import the parts). Documents that are not invoices are reported as errors, too.

### Re-Imports

A file counts as already imported if a non-deleted BelegManager document with the same file name
(original or stored name) has the same content (SHA-256). Then:

- if such a document has a Beleg (even one deleted in BelegManager), the file is **skipped** before
  the analysis: no Azure costs, and manual changes in BelegManager are kept;
- if none has a Beleg yet (e.g. a document added in BelegManager but not assigned), the file is
  analyzed and a new Beleg is created and linked to it.

A file with the same name but different content, or the same content under another name, is
imported as a new document and Beleg.

### CSV Import Log

`_import-log-<yyyyMMddHHmmss.SSS>.csv` (named like the run's backup) has one row per analyzed
document, or per file if it was skipped or its analysis failed:

```csv
OriginalPath,BelegID,BelegName,BelegDate,InvoiceTotal,InvoiceTotalConfidence,VatRate,Status,Error
C:\Users\<you>\Documents\BelegManager-Import\cafe1.pdf,123,Caffè from Bar Centrale to Max Mustermann,2026-08-08,12.00,0.84,7.00,imported,
C:\Users\<you>\Documents\BelegManager-Import\cafe2.pdf,77,Caffè from Bar Centrale to Max Mustermann,2026-08-09,8.50,,,skipped,
C:\Users\<you>\Documents\BelegManager-Import\scan.png,,,,,,,failed,no document recognized
```

`Status` is `imported`, `skipped` (already imported unchanged) or `failed`; `Error` holds the reason,
which is also logged as a warning on the console.

## 🛡️ Exit Codes and Troubleshooting

| Exit code | Meaning                                                                                         |
|-----------|-------------------------------------------------------------------------------------------------|
| 0         | Success: every file was imported or skipped as already imported (or there were no files)        |
| 1         | The run did not start or was interrupted (configuration, database, backup, Ctrl-C); see `Error:` |
| 2         | The run completed, but documents failed (analysis, not an invoice, further invoices, database) |

- **Exit code 2**: check the warnings and the `Status`/`Error` columns of the CSV log. A wrong key
  (HTTP 401) fails every file at once; an unreachable endpoint is retried until `--di-timeout`.
- **Undo a run**: close BelegManager, replace `BelegManager.db4` with the backup taken at its start
  and remove the files the run copied into the data directory.

## 🔒 Security

- **Keep the Azure key out of the command line**: `--di-key` shows up in the process list and shell
  history; use `DI_KEY` in the environment or `.env`, and rotate the key if it leaked.
- **Your invoices are sent to Azure**: choose the resource's region and tier accordingly.
- **Backups contain the same sensitive data as the database**; store and delete them accordingly.

See [SECURITY.md](SECURITY.md) for how to report a vulnerability.

## 📜 Disclaimer

This software is currently in the test phase. No further liability is assumed. Use at your own risk.

Hermine is an independent project and not affiliated with or endorsed by the makers of
SteuerSparErklärung® or by Microsoft®. Azure® is a trademark of Microsoft Corporation;
SteuerSparErklärung® and Harry Potter® are trademarks of their respective owners. For the use of the
name Schulte development see [TRADEMARK.md](TRADEMARK.md).

## 💬 Feedback

Questions, issues or suggestions: open an [issue](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues).
To contribute, see [CONTRIBUTING.md](CONTRIBUTING.md) and [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## 🎨 Project Name Inspiration

Project name "Hermine" is inspired by the resourceful and knowledgeable character
[Hermione Granger](https://en.wikipedia.org/wiki/Hermione_Granger) from the Harry
Potter® series.
