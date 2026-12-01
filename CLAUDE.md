# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

Go CLI (`Sse-BelMngr-Hermine`) that sends local invoice files (pdf/jpg/png/tif) to Azure AI Document
Intelligence (`prebuilt-invoice`, REST API `2024-11-30`) and writes the results into the SQLite
database of the third-party desktop app "SteuerSparErklärung BelegManager" (Windows-first product).

## Commands

Go version comes from `go.mod` (`GOTOOLCHAIN=auto` downloads it). On this dev machine the system
`go` is older, so put the downloaded toolchain first:

```bash
export PATH=$HOME/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.27.4.linux-amd64/bin:$PATH:$HOME/go/bin
```

```bash
go build ./...
go test -race ./...                                                   # all tests
go test -race -run 'TestImporter_Run_belegManager' ./internal/importer   # single test
go test -fuzz=FuzzParseVATRate ./internal/docintel                     # fuzz VAT parsing
golangci-lint run ./...        # v2, config in .golangci.yml (default: all, see disables)
golangci-lint fmt              # gofumpt + goimports (local prefix = module path)
govulncheck ./...
GOOS=windows go build ./...    # Windows is the main target; keep it compiling
```

Tools installed with a non-matching Go refuse this module ("built with go1.26"); install them with
`GOTOOLCHAIN=go1.27.4 go install …`.

`TestClient_Analyze_live` (internal/docintel) calls real Azure and is skipped unless `DI_ENDPOINT`
and `DI_KEY` are set in the environment (the test does not read `.env`).

## Architecture (big picture)

Packages (details: `docs/ARCHITECTURE.md`, decisions: `docs/adr/`):
- `main.go` – signal.NotifyContext (Ctrl-C cancels, rolls back), build info via `-ldflags -X`.
- `internal/cli` – cobra config (flag > env with `-`→`_` > default; `.env` in cwd; no viper, no
  config file: hidden `--config` only errors, ADR 0007), default paths (Documents known folder /
  XDG), slog setup, run flow.
- `internal/docintel` – raw REST client: submit, poll `Operation-Location`, retry 408/429/5xx with
  backoff + `Retry-After`, per-document `--di-timeout`.
- `internal/belegmanager` – `Store`: open + validate DB (schema **22003**, six `BmDoc_*` tables,
  else refuse), `VACUUM INTO` backup `BelegManager-schultedevbackup-<yyyyMMddHHmmss>.db4`, opt-in
  pruning (`--keep-backups`, default 0 = keep all). `Tx`: writes rows, removes copied files on rollback.
- `internal/importer` – errgroup worker pool (`--concurrency`), single writer, one transaction per
  document, invoice → Beleg mapping, `_import-log-<timestamp>.csv` in the data directory.
- `internal/logctx` – slog logger in the context; errors are wrapped and logged once at the boundary.

BelegManager data model as used here (we do not own this schema; match what the app writes):
- `BmDoc_Asset` = the file (copied into the data directory, `internalPath` = stored file name),
  `BmDoc_Beleg` = the receipt, `BmDoc_Kategorie` = categories (vendor and customer names become
  categories), `BmDoc_LinkTable` = links `sourceUuid → targetUuid` (asset→beleg, category→beleg).
- UUIDs are stored with braces: `{xxxxxxxx-…}`; timestamps as `2006-01-02T15:04:05.000Z` (local
  time with literal `Z`, unconfirmed against BelegManager).
- Re-import: a non-deleted asset with the file's name (by `name` or `internalPath`) and the same
  SHA-256 content means "already imported": if it has a linked Beleg (even a deleted one), the file
  is skipped before analysis (`Store.FindImportedBeleg`, no Azure call, Beleg untouched); if
  unassigned, it is analyzed and gets a new Beleg. Only the first invoice of a multi-invoice file is
  imported.
- Exit codes: 0 success, 1 error/interrupted, 2 run completed but documents failed
  (`errImportFailures`); CSV log columns end with `Status` (imported/skipped/failed) and `Error`.

## Rules

- Never read from or write to a real BelegManager data directory (on the maintainer's machine:
  `~/Dokumente/BelegManager-Daten`); `.claude/settings.json` denies Read/Edit there. Tests use
  `internal/belegmanager/testdata/BelegManager_empty.db4`, which is schema-identical; always work on
  a copy in `t.TempDir()`. When running the binary, always pass an explicit temporary
  `--beleg-manager-data-directory` (the default points at the real data).
- Commits follow Conventional Commits; release-please derives versions and CHANGELOG.md from them
  (do not edit CHANGELOG.md by hand). Releases ship binaries via GoReleaser (`.goreleaser.yaml`).
- GitHub Actions are pinned by commit SHA with a version comment; Renovate updates them.
- Branch protection requires the checks `test`, `lint`, `build` and `SonarCloud Code Analysis`;
  keep these job names in `ci.yml` (`test` is the gate job over the OS matrix).
- `docs/modernization-audit-2026-12.md` holds the rated improvement backlog and its status.
