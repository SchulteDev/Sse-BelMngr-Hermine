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

The `Makefile` is the single entry point (`make help` lists targets); CI runs the same targets.

```bash
make check     # definition of done (everything except mutation)
make quick     # build, vet, lint, tests – what the Stop hook runs
make mutation  # gremlins, slow (~1 min)
make sonar     # SonarQube Cloud result for the branch (PR=<n>: pull request), after CI ran
go test -race -run 'TestImporter_Run_belegManager' ./internal/importer   # single test
```

Tools installed with a non-matching Go refuse this module ("built with go1.26"); `make tools`
installs them in the pinned versions with the go.mod Go.

## Definition of done

- `make check` passes. Thresholds (`.testcoverage.yml`, `.gremlins.yaml`) only go up: never
  lower one or add an exclusion to get green; write tests.
- Hooks (`.claude/hooks/`, tested by `make test-hooks`) report lint/vet findings after each Go
  edit, block Bash commands that could touch real data, and run `make quick` before you stop:
  fix what they report. After a push, run `make sonar` once CI has finished.
- Engineering philosophy (guard what you fix, YAGNI, comments, docs): `CONTRIBUTING.md`,
  section "Engineering Philosophy".

## Code navigation (gopls)

- Symbols (definition, references, hover, call hierarchy, workspace symbols, renames): use the
  LSP tool (gopls). Text in comments, strings and config: Grep.
- findReferences finds, Grep proves: never delete a symbol as unused on an LSP result alone.
- A broken or missing LSP is a finding: say so instead of silently falling back.
- Subagents do not inherit this section: repeat it in their brief.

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

BelegManager owns the database schema; write rows exactly the way the app does. Data model,
re-import detection, transactions and exit codes: `docs/ARCHITECTURE.md` ("Key Invariants",
"BelegManager Data Model"); user-visible behavior: `README.md`.

## Rules

- Never read from or write to a real BelegManager data directory (on the maintainer's machine:
  `~/Dokumente/BelegManager-Daten`); `.claude/settings.json` denies Read/Edit there. Tests use
  `internal/belegmanager/testdata/BelegManager_empty.db4`, which is schema-identical; always work on
  a copy in `t.TempDir()`. When running the binary, always pass an explicit temporary
  `--beleg-manager-data-directory` (the `env` in `.claude/settings.json` makes runs without it fail).
- Commits follow Conventional Commits; release-please derives versions and CHANGELOG.md from them
  (do not edit CHANGELOG.md by hand). Releases ship binaries via GoReleaser (`.goreleaser.yaml`).
- Windows tests run only in CI (`make cross` just compiles them). Provoke errors portably (e.g. a
  name escaping `os.Root` such as `../x`), not via permissions or file-as-directory paths; put
  OS-specific tests in `_unix_test.go` / `_windows_test.go`.
- GitHub Actions are pinned by commit SHA with a version comment; Renovate updates them.
- Branch protection requires the checks `test`, `lint`, `build` and `SonarCloud Code Analysis`;
  keep these job names in `ci.yml` (`test` is the gate job over the OS matrix).
