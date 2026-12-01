# Modernization audit — December 2026

## Status (2026-12-01)

**Implemented** (main commits):

| Items | Commits |
|-------|---------|
| A1–A9 (A9 default changed to keep all backups) | `7aa4702`, `9507a66` |
| B1 package layout, B5 interfaces | `6180d2e`, `497c1a7` |
| B2 context/Ctrl‑C, B3 no globals, C5 precedence test | `e79115b` |
| B6 slog, B7 error idiom | `60b2a35` |
| B8 streamed uploads, B9 `os.Root` | `9b3203c`, `1017d05` |
| B10 modernizers, B11 hygiene | `3d92d1c`, `1083fc5`, `6180d2e` |
| B12 content hash re-import detection (refined) | `b854f0e`, `960e25a` |
| C1–C3 tests, C4 fuzzing | `7aa4702`, `497c1a7`, `3d92d1c`, `9844ba9` |
| D1 GoReleaser, D2–D4 CI/govulncheck/pinning | `c8b1449`, `8b8de7a` |
| D5 tool directive, `--version`; D6 Sonar from CI | `215d2b7`, `e21df2a`, `3923572` |
| Formatters (gofumpt, goimports); `CONFIG` env ignored | `6a054b2`, `462abf5` |
| E1–E3 README, ARCHITECTURE, ADRs, CONTRIBUTING, SECURITY, CLAUDE.md (instead of `AGENTS.md`) | this docs update |

**Skipped:**

- B13 (drop viper/godotenv), B14 (Azure SDK, see [ADR 0001](adr/0001-raw-rest-client-for-document-intelligence.md)),
  B15 (ORM/sqlc): skipped as rated.
- From review: timestamps are written in local time but labelled `Z`; left as is until
  BelegManager's own format is confirmed on real data.
- From review: a retried analyze `POST` whose first attempt reached Azure may be billed twice;
  accepted.

**Follow-ups:**

- Confirm BelegManager's timestamp format (local vs. UTC) and fix if needed.
- Cut the first release with binaries (next release-please release) and check its artifacts and
  `gh attestation verify`.
- Enable GitHub private vulnerability reporting (referenced by `SECURITY.md`).
- Optional: detect a running BelegManager before writing (A6 remainder).

---

Scope: whole repository at `bd1223b` (≈2.4k LOC Go, 2 packages, 4 GitHub workflows).
Rating = value for this project, ★★★★★ (do now) … ★ (skip). Effort: S < ½ day, M ≈ 1 day, L > 1 day.

## A. Correctness bugs (found during the audit)

| #  | Finding | Where | Rating | Effort |
|----|---------|-------|--------|--------|
| A1 | **Transaction commits on error.** `finishTransaction` only rolls back on panic; when `createOrUpdateBeleg` or `linkCategoryToBeleg` returns an error, the half-written Beleg/Asset/links are *committed*. The copied file in the BelegManager directory is also left behind. | `hermine/beleg-manager-db.go:94`, `hermine/import.go:1246` | ★★★★★ | S |
| A2 | **Polling never terminates.** `pollUntilCompletion` loops forever on status `failed`, on persistent HTTP errors and on non-2xx codes; there is no overall deadline and no cancellation. | `hermine/document-intelligence.go:648` | ★★★★★ | S |
| A3 | **Unbounded concurrency against Azure.** One goroutine per file, all hitting the DI API at once → 429 storms (F0 tier allows very few TPS); `Retry-After` is ignored, fixed 1 s sleep. | `hermine/import.go:1178` | ★★★★ | S |
| A4 | **UTF‑8 broken by byte slicing.** `itemContent[:37]` cuts multibyte runes (ä, ö, ü, ß, €) → invalid UTF‑8 written into the BelegManager DB. | `hermine/document-intelligence-types.go:864` | ★★★★ | S |
| A5 | **Panics as control flow.** `sqlx.MustOpen`, `log.Panicf` on version/table checks and on `os.Open` of the data dir turn ordinary user errors (wrong path, unsupported DB version) into stack traces. | `beleg-manager-db.go`, `cli/control.go` | ★★★★ | S |
| A6 | **Backup is a raw file copy.** Not consistent if BelegManager has the DB open or uses WAL/journal; `VACUUM INTO` (or the SQLite backup API) gives a consistent snapshot. Also no check that BelegManager is closed. | `beleg-manager-db.go:75` | ★★★ | S |
| A7 | **Config plumbing swallows errors.** `bindFlags` ignores `Set`/`BindPFlag` errors; unreadable `--config` file only prints and continues; viper default for `log-level` is a `logrus.Level`, not a string. | `cli/command.go` | ★★★ | S |
| A8 | **Wrong default data directory on localized systems.** Default is `$HOME/Documents/...`; on a German Linux desktop the XDG documents dir is `~/Dokumente`, and on Windows the Documents folder is often redirected to OneDrive. Resolve via `xdg-user-dir`/`XDG_DOCUMENTS_DIR` (Linux) and the Documents known folder (Windows). | `cli/command.go` | ★★★ | S |
| A9 | **Backups pile up forever.** A real data dir already holds 47 `-schultedevbackup-` copies (~1 MB each), one per run. Add retention (`--keep-backups`, default 10). | `beleg-manager-db.go:75` | ★★★ | S |

Verified against a read-only copy of a real BelegManager database: schema version 22003 and all `BmDoc_*` tables are identical to `hermine/testdata/BelegManager_empty.db4`, journal mode `delete`.

## B. Code & architecture

| #   | Recommendation | Rating | Effort |
|-----|----------------|--------|--------|
| B1  | **Package layout:** move code to `internal/` — `internal/docintel` (Azure client), `internal/belegmanager` (DB store + file ops), `internal/importer` (orchestration, CSV report), `internal/cli`. Keep `main.go` at the root so `go install …@latest` keeps working. Nothing should be importable from outside. | ★★★★ | M |
| B2  | **`context.Context` end to end** + `signal.NotifyContext` so Ctrl‑C cancels HTTP calls and rolls back the open transaction cleanly. | ★★★★ | S |
| B3  | **No package globals / `init()`:** a `Config` struct built in `RunE`, dependencies passed explicitly; remove `user.Current()` + `godotenv.Load()` side effects from `init()`. | ★★★★ | M |
| B4  | **Bounded worker pool** (`errgroup.SetLimit` or semaphore, `--concurrency` flag, default 2–4) + `Retry-After`‑aware backoff with jitter. | ★★★★ | S |
| B5  | **Small consumer-side interfaces** (`Analyzer`, `Store`) so the importer is unit-testable without Azure or a real DB file. | ★★★ | S |
| B6  | **`logrus` → `log/slog`** (stdlib; logrus is in maintenance mode). Removes a dependency, structured attrs stay. | ★★★ | M |
| B7  | **Error idiom:** wrap with `%w` and log once at the top instead of log‑and‑return in every layer (today the same error is logged 3–4 times). Typed sentinel errors (`ErrUnsupportedDBVersion`, `ErrNotAnInvoice`). | ★★★ | M |
| B8  | **Stream uploads** (`os.Open` as request body) instead of `ReadAll` + `string(...)` double copy. | ★★ | S |
| B9  | Pass the data directory as a path (not `*os.File`); use `os.Root` (Go 1.24+) to confine writes to the BelegManager directory. | ★★ | S |
| B10 | Apply Go 1.26 modernizers (`go fix ./...`): `sync.WaitGroup.Go`, `t.Context()`, `t.Chdir`, `for range n`, `min/max`, `errors.AsType`… | ★★ | S |
| B11 | Small hygiene: typo `getContentFieldCommaSeperated`, kebab-case file names → snake_case, doc comments on exported identifiers. | ★★ | S |
| B12 | Duplicate detection by content hash (SHA‑256) instead of file size. | ★★ | S |
| B13 | Drop viper + godotenv for a lean cobra + env binding. Works, but viper's precedence semantics are the documented user contract — only worth it if B3 makes it trivial. | ★ | M |
| B14 | Switch to Azure SDK / Entra ID auth. Raw REST is 150 LOC and API version `2024-11-30` (v4.0 GA) is current; an SDK would add many deps for little gain. **Skip.** | ★ | L |
| B15 | ORM / sqlc / hexagonal layering. Schema is owned by a third-party app; sqlx + 15 queries is the right size. **Skip.** | ★ | L |

## C. Tests

| #  | Recommendation | Rating | Effort |
|----|----------------|--------|--------|
| C1 | `httptest` tests for the DI client: success, `failed` status, 429 + `Retry-After`, timeout/cancel. Today only a live test exists (skipped in CI). | ★★★★ | S |
| C2 | Regression tests for A1 (rollback on error) and A4 (UTF‑8 truncation). | ★★★★ | S |
| C3 | Tests write copied DBs into `testdata/` and sleep 1 s → use `t.TempDir()`, inject a clock. Run with `-race`, collect coverage. | ★★★ | S |
| C4 | Fuzz test for VAT parsing (`getVat`). | ★★ | S |
| C5 | CLI precedence test (flag > env > config file > default). | ★★ | S |

## D. Build, CI, release, supply chain

| #  | Recommendation | Rating | Effort |
|----|----------------|--------|--------|
| D1 | **Release binaries with GoReleaser** (windows/amd64+arm64 first — SteuerSparErklärung is a Windows product; plus linux/darwin), checksums, SBOM, GitHub build-provenance attestation; triggered by the release‑please tag. Users no longer need a Go SDK. | ★★★★★ | M |
| D2 | **One CI workflow**: lint → test (`-race`, coverage) → build, matrix `ubuntu` + `windows`. Fix `branches: '*'` (does not match `feature/x`). `permissions: contents: read`, `concurrency` cancel-in-progress. | ★★★★ | S |
| D3 | **`govulncheck`** in CI and weekly schedule. | ★★★★ | S |
| D4 | Pin actions by commit SHA; Renovate `config:best-practices` keeps digests fresh. Pin golangci-lint version instead of `latest`. | ★★★ | S |
| D5 | Track dev tools via `tool` directive in `go.mod` (go-junit-report) instead of `@latest` installs; drop obsolete `-a -installsuffix cgo` flags; add `-trimpath`, version via `-ldflags -X`/`debug.ReadBuildInfo` and a `--version` flag. | ★★★ | S |

## D′. SonarCloud findings (main, 2026-12-01)

Quality gate: passed. Reliability C / Security C, driven by 2 open issues and 3 hotspots, all already covered above:

| Sonar rule | Location | Maps to | Status |
|------------|----------|---------|--------|
| `go:S8168` (bug) — add `defer tx.Rollback()` after `BeginTxx` | `hermine/beleg-manager-db.go:83` | A1 | fixed with A1 |
| `githubactions:S8545` (vulnerability) — `go install …@latest` is not reproducible | `.github/workflows/test.yml:22` | D5 | workflow replaced; final fix: `tool` directive in `go.mod` + `go tool go-junit-report` |
| 3 hotspots — use full commit SHA for actions | `lint.yml`, `test.yml`, `release-please.yml` | D4 | fixed (all actions SHA-pinned) |

| #  | Recommendation | Rating | Effort |
|----|----------------|--------|--------|
| D6 | Coverage is not shown in SonarCloud (automatic analysis cannot import it). Switch to CI-based analysis (`SonarSource/sonarqube-scan-action` after the test job, `sonar.go.coverage.reportPaths=coverage.out`). Needs a `SONAR_TOKEN` repo secret and automatic analysis turned off in SonarCloud. | ★★ | S |

## E. Documentation

| #  | Recommendation | Rating | Effort |
|----|----------------|--------|--------|
| E1 | README refresh: install from release binary first, Windows paths/examples, prerequisites are stale ("Go 1.25" vs `go 1.27.4`), security note (prefer env var over `--di-key` — flags are visible in the process list). | ★★★★ | S |
| E2 | `docs/ARCHITECTURE.md` (components, data flow, BelegManager schema assumptions, transaction model) + `docs/adr/` for the key decisions above. | ★★★ | S |
| E3 | `AGENTS.md` (build/test/lint commands, conventions) for AI-assisted maintenance; `CONTRIBUTING.md`, `SECURITY.md`. | ★★★ | S |

## Suggested order

1. A1–A7 + C1–C2 (bugs, with regression tests) — highest value, low risk.
2. B1–B7 + C3 (restructure; done in one pass to avoid touching every file twice).
3. D1–D5 (CI/release).
4. E1–E3 (docs reflect the final state).
5. B8–B12, C4–C5 opportunistically. B13–B15: skip.
