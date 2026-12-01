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

---

# Table Of Contents

* [🚀 Key Features](#-key-features)
* [🛠️ Installation](#%EF%B8%8F-installation)
    * [Prerequisites](#prerequisites)
    * [Windows](#windows)
    * [Linux and macOS](#linux-and-macos)
    * [Verifying a Download](#verifying-a-download)
    * [With Go](#with-go)
* [🌟 Usage](#-usage)
    * [Quickstart on Windows](#quickstart-on-windows)
    * [Quickstart on Linux](#quickstart-on-linux)
    * [Command-Line Flags](#command-line-flags)
* [⚙️ Configuration](#%EF%B8%8F-configuration)
    * [Environment Variables](#environment-variables)
    * [Configuration File](#configuration-file)
    * [Precedence](#precedence)
* [🎯 Workflow](#-workflow)
    * [What Gets Imported](#what-gets-imported)
    * [Re-Imports](#re-imports)
    * [CSV Import Log](#csv-import-log)
* [🛡️ Error Handling](#%EF%B8%8F-error-handling)
* [🔒 Security](#-security)
* [🖥️ Project Structure](#%EF%B8%8F-project-structure)
* [🔧 Development](#-development)
* [📚 Dependencies](#-dependencies)
* [📜 Disclaimer](#-disclaimer)
* [💬 Feedback](#-feedback)
* [🎨 Project Name Inspiration](#-project-name-inspiration)

---

## 🚀 Key Features

- **Invoice analysis** with the Azure AI Document Intelligence `prebuilt-invoice` model: vendor,
  customer, invoice number and date, total, VAT rate and line items from `jpg`, `pdf`, `png`, `tif`
  and `tiff` files.
- **Import into BelegManager**: each invoice becomes a Beleg with the original file attached, vendor
  and customer are linked as categories.
- **Safe by default**: the database schema is checked before anything is written, a consistent
  backup is taken before every run, and every document is imported in its own transaction that is
  rolled back completely on failure (including the copied file).
- **Re-import aware**: a file that was already imported unchanged (same name and content) is
  skipped without calling Azure, so it costs nothing and manual edits in BelegManager are kept.
- **Robust Azure access**: bounded concurrency, retries with backoff honoring `Retry-After`, and a
  per-document timeout.
- **Flexible configuration** via flags, environment variables, a `.env` file or a config file.
- **CSV import log** with one row per document in the BelegManager data directory.

---

## 🛠️ Installation

### Prerequisites

- **SteuerSparErklärung BelegManager** with its data directory (containing `BelegManager.db4`).
  Hermine supports database schema version 22003 only and refuses to touch any other version.
- **An Azure AI Document Intelligence resource** and its key and endpoint, see
  [Azure documentation 'Use Document Intelligence models'](https://learn.microsoft.com/en-us/azure/ai-services/document-intelligence/how-to-guides/use-sdk-rest-api?view=doc-intel-4.0.0&tabs=windows&pivots=programming-language-rest-api#set-your-environment-variables).
  The free tier (F0) works; keep `--concurrency` low because it allows only few requests per second.

Prebuilt binaries are attached to the
[GitHub releases](https://github.com/SchulteDev/Sse-BelMngr-Hermine/releases) for Windows, Linux and
macOS on `amd64` and `arm64`. Releases up to v0.1.3 ship source code only; for those use
[`go install`](#with-go).

### Windows

1. Download `Sse-BelMngr-Hermine_<version>_windows_amd64.zip` (or `_windows_arm64.zip` on ARM
   devices) from the [latest release](https://github.com/SchulteDev/Sse-BelMngr-Hermine/releases/latest).
2. Extract it to a folder of your choice, e.g. `%LOCALAPPDATA%\Programs\Sse-BelMngr-Hermine`, and
   optionally add that folder to your `PATH`.
3. The binaries are not code-signed. If Windows blocks the downloaded file, unblock it with
   `Unblock-File .\Sse-BelMngr-Hermine.exe` (or *Properties → Unblock*).

### Linux and macOS

```shell
tar -xzf Sse-BelMngr-Hermine_<version>_linux_amd64.tar.gz Sse-BelMngr-Hermine
install -m 0755 Sse-BelMngr-Hermine ~/.local/bin/
```

Use the `darwin_arm64` / `darwin_amd64` archive on macOS. The macOS binaries are not notarized; if
Gatekeeper refuses to run a binary downloaded with a browser, remove the quarantine flag with
`xattr -d com.apple.quarantine Sse-BelMngr-Hermine`.

### Verifying a Download

Every release contains a SHA-256 checksum file, an SPDX SBOM (`*.sbom.json`) per archive and a
signed GitHub build provenance attestation for the archives and the checksum file:

```shell
sha256sum --ignore-missing -c Sse-BelMngr-Hermine_<version>_checksums.txt
gh attestation verify Sse-BelMngr-Hermine_<version>_linux_amd64.tar.gz --repo SchulteDev/Sse-BelMngr-Hermine
```

On Windows, compare `Get-FileHash .\Sse-BelMngr-Hermine_<version>_windows_amd64.zip` with the
checksum file; `gh attestation verify` works the same way.

### With Go

```shell
go install github.com/SchulteDev/Sse-BelMngr-Hermine@latest
```

This needs the Go version from [`go.mod`](go.mod) (1.27); with `GOTOOLCHAIN=auto` (the default) an
older Go downloads it automatically. `Sse-BelMngr-Hermine --version` shows the installed version.

---

## 🌟 Usage

> [!IMPORTANT]
> Close BelegManager before running Hermine. Hermine does not detect a running BelegManager, and both
> writing to the database at the same time is not supported.

Hermine has no subcommands: one run imports all files matching `--files-to-import-glob` into the
BelegManager data directory and exits.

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
3. Close BelegManager and run in PowerShell:

   ```powershell
   cd $env:LOCALAPPDATA\Programs\Sse-BelMngr-Hermine   # the folder with Hermine and .env
   .\Sse-BelMngr-Hermine.exe
   ```

4. Open BelegManager and check the new Belege. The import log `_import-log-<timestamp>.csv` is in
   `Documents\BelegManager-Daten`.

To import from somewhere else, pass a glob pattern, e.g.
`.\Sse-BelMngr-Hermine.exe -f "$env:USERPROFILE\Downloads\Rechnungen\**\*.{pdf,PDF}"`.

### Quickstart on Linux

The default directories are below your XDG documents directory (e.g. `~/Dokumente` on a German
desktop, otherwise usually `~/Documents`).

```shell
cat > .env <<'EOF'
DI_ENDPOINT=https://<your-resource>.cognitiveservices.azure.com/
DI_KEY=<your-azure-ai-key>
EOF
chmod 600 .env

Sse-BelMngr-Hermine \
  --files-to-import-glob "$HOME/Dokumente/Rechnungen/**/*.{pdf,PDF}" \
  --beleg-manager-data-directory "$HOME/Dokumente/BelegManager-Daten"
```

Example output:

```text
time=09:55:20 level=INFO msg="Backed up BelegManager database" backup_file=/home/max/Dokumente/BelegManager-Daten/BelegManager-schultedevbackup-20261201095520.db4
time=09:55:23 level=INFO msg="New Beleg created" file=/home/max/Dokumente/Rechnungen/cafe1.pdf document=1 beleg_id=123 beleg_name="Caffè from Bar Centrale to Max Mustermann"
time=09:55:24 level=INFO msg="File already imported, skipped" file=/home/max/Dokumente/Rechnungen/cafe2.pdf beleg_id=77 beleg_name="Caffè from Bar Centrale to Max Mustermann"
time=09:55:24 level=INFO msg="Wrote CSV import log" csv_log_file=/home/max/Dokumente/BelegManager-Daten/_import-log-20261201095524.csv
```

### Command-Line Flags

`<Documents>` is your documents folder: the Documents known folder on Windows (honors OneDrive
redirection), the XDG documents directory on Linux, `~/Documents` on macOS.

| Flag                             | Short | Default                                                                       | Description                                                                                       |
|----------------------------------|-------|-------------------------------------------------------------------------------|---------------------------------------------------------------------------------------------------|
| `--di-endpoint`                  |       | *required*                                                                    | Azure AI Document Intelligence endpoint                                                           |
| `--di-key`                       |       | *required*                                                                    | Azure AI Document Intelligence key (prefer `DI_KEY`, see [Security](#-security))                  |
| `--files-to-import-glob`         | `-f`  | `<Documents>/BelegManager-Import/**/*.{jpg,JPG,pdf,PDF,png,PNG,tif,TIF,tiff,TIFF}` | Glob pattern identifying the documents to import (`**` matches subdirectories)                    |
| `--beleg-manager-data-directory` |       | `<Documents>/BelegManager-Daten`                                              | Path to the BelegManager data (the directory containing `BelegManager.db4`)                       |
| `--concurrency`                  |       | `2`                                                                           | Maximum number of documents analyzed concurrently                                                 |
| `--di-timeout`                   |       | `5m`                                                                          | Maximum duration for analyzing one document with Azure AI Document Intelligence, e.g. `90s`, `10m` |
| `--keep-backups`                 |       | `0`                                                                           | Number of BelegManager database backups to keep, older ones are deleted (`0` keeps all backups)  |
| `--log-level`                    | `-l`  | `info`                                                                        | Log level: `trace`, `debug`, `info`, `warn`, `error` (`fatal` and `panic` are treated as `error`) |
| `--config`                       | `-c`  | *none*                                                                        | Config file path                                                                                  |
| `--version`                      | `-v`  |                                                                               | Print version, commit and build date                                                              |
| `--help`                         | `-h`  |                                                                               | Show the help, including the resolved default paths                                               |

A custom glob pattern is matched case-sensitively; list both spellings of the extension if needed,
e.g. `*.{pdf,PDF}`.

---

## ⚙️ Configuration

### Environment Variables

Every flag except `--config` can also be set with an environment variable named like the flag,
upper-cased and with `-` replaced by `_`:

| Flag                             | Environment variable           |
|----------------------------------|--------------------------------|
| `--di-endpoint`                  | `DI_ENDPOINT`                  |
| `--di-key`                       | `DI_KEY`                       |
| `--files-to-import-glob`         | `FILES_TO_IMPORT_GLOB`         |
| `--beleg-manager-data-directory` | `BELEG_MANAGER_DATA_DIRECTORY` |
| `--concurrency`                  | `CONCURRENCY`                  |
| `--di-timeout`                   | `DI_TIMEOUT`                   |
| `--keep-backups`                 | `KEEP_BACKUPS`                 |
| `--log-level`                    | `LOG_LEVEL`                    |

Generic names such as `LOG_LEVEL` or `CONCURRENCY` also take effect if they were set for other tools.
A `.env` file in the **current working directory** is loaded at start. Variables already set in the
environment are not overridden by it. The config file path can only be given with `--config`/`-c`;
a `CONFIG` environment variable is ignored.

### Configuration File

The keys are the flag names. The format follows the file extension (YAML, JSON, TOML, …):

```yaml
# hermine.yaml
di-endpoint: "https://<your-resource>.cognitiveservices.azure.com/"
files-to-import-glob: "C:/Users/<you>/Documents/Rechnungen/**/*.{pdf,PDF}"
beleg-manager-data-directory: "C:/Users/<you>/Documents/BelegManager-Daten"
concurrency: 2
di-timeout: "5m"
keep-backups: 20
log-level: "debug"
```

```shell
Sse-BelMngr-Hermine -c hermine.yaml
```

Keep `di-key` out of the config file if you can; set `DI_KEY` in the environment or in `.env`.

### Precedence

flag > environment variable (including `.env`) > config file > default.

---

## 🎯 Workflow

1. **Resolve the configuration** and check that `BelegManager.db4` exists in the data directory.
2. **Find the files** matching `--files-to-import-glob`. If there are none, Hermine stops here
   without touching the database.
3. **Validate the database**: schema version 22003 and the tables `BmDoc_Asset`, `BmDoc_Beleg`,
   `BmDoc_Kategorie`, `BmDoc_LinkTable`, `BmDoc_Person` and `BmDoc_Steuerfall` must be present,
   otherwise Hermine refuses to run.
4. **Back up the database** with `VACUUM INTO` to
   `BelegManager-schultedevbackup-<yyyyMMddHHmmss>.db4` next to it. With `--keep-backups N` (N > 0)
   only the N newest backups are kept afterwards.
5. **Skip already imported files**: a file already imported unchanged (see [Re-Imports](#re-imports))
   is neither analyzed nor written again.
6. **Analyze** the other files with the `prebuilt-invoice` model, at most `--concurrency` at a time.
   Retryable failures (network errors, HTTP 408, 429, 5xx) are retried with exponential backoff and
   jitter, honoring `Retry-After`, until `--di-timeout` for that document is reached.
7. **Import** each analyzed invoice in its own database transaction, one at a time (SQLite has a
   single writer). If anything fails, the transaction is rolled back and a file already copied into
   the data directory is removed again.
8. **Write the CSV import log** `_import-log-<yyyyMMddHHmmss>.csv` into the data directory.

The source files are neither moved nor deleted. You can leave them in the import folder: the next
run skips them unchanged, so they cost no further Azure analysis.

**Ctrl-C** cancels the run: running Azure requests are aborted, the open transaction is rolled back,
the CSV log is still written and Hermine exits with code 1. A second Ctrl-C terminates immediately.

### What Gets Imported

For every document of a file that the model classifies as invoice:

| BelegManager      | Source                                                                                                          |
|-------------------|-----------------------------------------------------------------------------------------------------------------|
| Beleg name        | `<item> from <vendor> to <customer>` for a single line item (item cut to 40 characters), otherwise `Invoice <number> from <vendor> to <customer>` |
| Number            | `InvoiceId`                                                                                                     |
| Date              | `InvoiceDate`                                                                                                   |
| Amount            | `InvoiceTotal`                                                                                                  |
| VAT rate          | the rate of `TaxDetails` if there is exactly one, otherwise empty                                               |
| Comment           | the line items and the confidence of `InvoiceTotal`                                                             |
| Categories        | vendor name and customer name (created if missing, skipped if empty)                                           |
| Document (asset)  | the file, copied into the data directory; if the name is taken, with a `_<yyyyMMddHHmmss>` suffix               |

A file is stored as one document in BelegManager, which belongs to one Beleg. If a file contains
several invoices, only the first one is imported; the others are reported as errors. Documents that
are not invoices are not imported and reported as errors, too.

### Re-Imports

A file counts as already imported if a non-deleted BelegManager document with the same file name
(original or stored name) has the same content (SHA-256). Then:

- if the document has a Beleg, the file is **skipped** before the analysis: no Azure costs, and
  manual changes in BelegManager are kept. This also holds if the Beleg was deleted in BelegManager,
  so it is not created again;
- if the document has no Beleg yet (e.g. a document added in BelegManager but not assigned), the
  file is analyzed and a new Beleg is created and linked to it.

A file with the same name but different content is imported as a new document and Beleg.

### CSV Import Log

One row per analyzed document, or per file if it was skipped or its analysis failed:

```csv
OriginalPath,BelegID,BelegName,BelegDate,InvoiceTotal,InvoiceTotalConfidence,VatRate,Status,Error
C:\Users\<you>\Documents\BelegManager-Import\cafe1.pdf,123,Caffè from Bar Centrale to Max Mustermann,2026-08-08,12.00,0.84,7.00,imported,
C:\Users\<you>\Documents\BelegManager-Import\cafe2.pdf,77,Caffè from Bar Centrale to Max Mustermann,2026-08-09,8.50,,,skipped,
C:\Users\<you>\Documents\BelegManager-Import\scan.png,,,,,,,failed,no document recognized
```

`Status` is `imported`, `skipped` (already imported unchanged, not analyzed again) or `failed`;
`Error` holds the reason of a failure, which is also in the console log (`level=WARN`). Skipped rows
show the existing Beleg and no analysis values.

---

## 🛡️ Error Handling

| Situation                                                        | Behavior                                                                                       |
|------------------------------------------------------------------|------------------------------------------------------------------------------------------------|
| Missing required flag, invalid value, unreadable config file     | Error, exit code 1, nothing is touched                                                         |
| `BelegManager.db4` missing, other schema version, missing tables | Error, exit code 1, nothing is written                                                         |
| Backup fails                                                     | Error, exit code 1, nothing is imported                                                        |
| Deleting old backups fails                                       | Warning, the run continues                                                                     |
| Network error, HTTP 408/429/5xx from Azure                       | Retried with backoff until `--di-timeout`, then the file is reported as failed                 |
| Other HTTP 4xx (e.g. wrong key or endpoint), analysis `failed`   | The file is reported as failed, no retry                                                       |
| No document recognized, not an invoice, further invoices in a file | Reported for that document, nothing imported for it                                          |
| Database error while importing                                   | The document's transaction is rolled back and its copied file removed; other files continue   |
| Ctrl-C                                                           | Requests aborted, open transaction rolled back, CSV log written, exit code 1                   |

Failures of single files do not stop the run, but they set its exit code, so that scripts and the
Windows Task Scheduler can detect them:

| Exit code | Meaning                                                                                         |
|-----------|-------------------------------------------------------------------------------------------------|
| 0         | Success: every file was imported or skipped as already imported (or there were no files)        |
| 1         | Error: the run did not start or was interrupted (configuration, database, backup, Ctrl-C)       |
| 2         | The run completed, but documents failed (analysis, not an invoice, further invoices, database) |

Check the warnings in the console and the `Status`/`Error` columns of the CSV import log. A file
with several invoices is only reported once: its first invoice is imported, so the next run skips the
file. Split such files and import the parts.

To undo a run, close BelegManager and replace `BelegManager.db4` with the backup taken at its start
(and remove the files it copied into the data directory).

---

## 🔒 Security

- **Keep the Azure key out of the command line.** `--di-key` is visible in the process list and in
  your shell history; set `DI_KEY` in the environment or in a `.env` file (`.env` is git-ignored in
  this repository) instead.
- **Your invoices are sent to Azure.** Files are uploaded to the Document Intelligence resource you
  configure; choose its region and pricing tier accordingly.
- **Hermine writes into your local BelegManager database** and data directory. It backs up the
  database before every run; backups are kept unless you set `--keep-backups`.

See [SECURITY.md](SECURITY.md) for how to report a vulnerability.

---

## 🖥️ Project Structure

- [`main.go`](main.go): entry point; Ctrl-C handling and build information.
- [`internal/cli`](internal/cli): flags, configuration (flag > env > config file > default),
  default paths, logging setup and the run.
- [`internal/docintel`](internal/docintel): REST client for Azure AI Document Intelligence
  (`prebuilt-invoice`, API `2024-11-30`) with retries, plus the result types.
- [`internal/belegmanager`](internal/belegmanager): BelegManager database and data directory:
  validation, backups, transactions creating assets, Belege, categories and links.
- [`internal/importer`](internal/importer): worker pool, single writer, mapping of invoices to
  Belege, CSV import log.
- [`internal/logctx`](internal/logctx): carries the `slog` logger in the context.
- [`docs`](docs): [architecture](docs/ARCHITECTURE.md) and [decision records](docs/adr).

---

## 🔧 Development

See [CONTRIBUTING.md](CONTRIBUTING.md) for prerequisites, build, test and lint commands and the
commit conventions, and [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for how Hermine works inside.

---

## 📚 Dependencies

- [Cobra](https://github.com/spf13/cobra) for the command line.
- [Viper](https://github.com/spf13/viper) and [godotenv](https://github.com/joho/godotenv) for
  configuration.
- [sqlx](https://github.com/jmoiron/sqlx) with the pure-Go SQLite driver
  [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) (no cgo needed).
- [doublestar](https://github.com/bmatcuk/doublestar) for glob patterns with `**`.
- [google/uuid](https://github.com/google/uuid), [golang.org/x/sync](https://pkg.go.dev/golang.org/x/sync)
  (errgroup) and [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) (Windows known folders).
- [Azure® AI Document Intelligence](https://azure.microsoft.com/en-us/products/ai-services/ai-document-intelligence)
  through its REST API (no Azure SDK).
- Logging uses the standard library's `log/slog`.

---

## 📜 Disclaimer

This software is currently in the test phase. No further liability is assumed. Use at your own risk.

Hermine is an independent project and not affiliated with or endorsed by the makers of
SteuerSparErklärung® or by Microsoft®. Azure® is a trademark of Microsoft Corporation;
SteuerSparErklärung® and Harry Potter® are trademarks of their respective owners. For the use of the
name Schulte development see [TRADEMARK.md](TRADEMARK.md).

---

## 💬 Feedback

If you have any questions, issues, or suggestions, feel free to open an issue in
the [GitHub Issues Section](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues).

---

## 🎨 Project Name Inspiration

Project name "Hermine" is inspired by the resourceful and knowledgeable character
[Hermione Granger](https://en.wikipedia.org/wiki/Hermione_Granger) from the Harry
Potter® series.
