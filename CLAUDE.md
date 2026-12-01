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
go test -race ./...                              # all tests
go test -race -run 'Test_importIntoBelegManager' ./...   # single test
golangci-lint run ./...                          # v2, config in .golangci.yml (default: all, see disables)
govulncheck ./...
GOOS=windows go build ./...                      # Windows is the main target; keep it compiling
```

Tools installed with a non-matching Go refuse this module ("built with go1.26"); install them with
`GOTOOLCHAIN=go1.27.4 go install …`.

`Test_enqueueAnalysisAndWaitForCompletion` calls real Azure and is skipped unless `DI_ENDPOINT` and
`DI_KEY` are set (also read from `.env`).

## Architecture (big picture)

Flow per run: resolve config (flag > env with `-`→`_` > `--config` file > default, via cobra+viper)
→ glob input files → open + validate the BelegManager DB (schema version **22003** and six
`BmDoc_*` tables, otherwise refuse) → back up the DB as
`BelegManager-schultedevbackup-<yyyyMMddHHmmss>.db4` next to it → analyze files concurrently
against Azure (submit, then poll the `Operation-Location` URL) → import each analyzed invoice in
its own transaction, serialized (single writer) → write `_import-log-<timestamp>.csv` into the
BelegManager data directory.

BelegManager data model as used here (we do not own this schema; match what the app writes):
- `BmDoc_Asset` = the file (copied into the data directory, `internalPath` = file name),
  `BmDoc_Beleg` = the receipt, `BmDoc_Kategorie` = categories (vendor and customer names become
  categories), `BmDoc_LinkTable` = links `sourceUuid → targetUuid` (asset→beleg, category→beleg).
- UUIDs are stored with braces: `{xxxxxxxx-…}`; timestamps as `2006-01-02T15:04:05.000Z`.
- Re-import of a file whose name and size match an existing, non-deleted asset updates the linked
  Beleg instead of creating a new one.

## Rules

- Never read from or write to a real BelegManager data directory (on the maintainer's machine:
  `~/Dokumente/BelegManager-Daten`). Tests use `hermine/testdata/BelegManager_empty.db4`, which is
  schema-identical; always work on a copy in `t.TempDir()`.
- Commits follow Conventional Commits; release-please derives versions and CHANGELOG.md from them
  (do not edit CHANGELOG.md by hand). Releases ship binaries via GoReleaser (`.goreleaser.yaml`).
- GitHub Actions are pinned by commit SHA with a version comment; Renovate updates them.
- `docs/modernization-audit-2026-12.md` holds the rated improvement backlog.
