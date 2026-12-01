# Contributing

Thanks for your interest in Hermine! Issues and pull requests are welcome. For larger changes,
please open an issue first. How the code is organized is described in
[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md), key decisions in [docs/adr](docs/adr).

## Prerequisites

- **Go** in the version from [`go.mod`](go.mod). Any Go ≥ 1.21 with `GOTOOLCHAIN=auto` (the
  default) downloads it automatically; `go version` inside the repository shows the active one.
- **GNU make** and **bash** (on Windows: Git Bash).
- **golangci-lint v2**, **govulncheck** and **gremlins** in the versions pinned in the `Makefile`.
  `make tools` installs them, built with the module's Go (a golangci-lint built with an older Go
  refuses to lint a newer module).

## Commands

```shell
make help                                         # list all targets
make check                                        # all quality gates except mutation testing
make fmt                                          # format (gofumpt, goimports)
make hooks                                        # enable the git hooks in .githooks
go run . --help                                   # run the CLI
go test -run TestImporter_Run_belegManager ./internal/importer   # a single test
go test -fuzz=FuzzParseVATRate ./internal/docintel             # fuzzing (stop with Ctrl-C or -fuzztime=30s)
```

When you run the binary yourself, always pass `--beleg-manager-data-directory` pointing to a
**copy** (see below), never to your real BelegManager data.

## Tests and Test Data

- **Never use real BelegManager data** in tests, fixtures, issues or pull requests: it contains tax
  receipts and personal data.
- Database tests use `internal/belegmanager/testdata/BelegManager_empty.db4`, an empty database
  with the supported schema (version 22003). Tests copy it into `t.TempDir()` and work on the copy;
  never modify the fixture or write into `testdata/`.
- `TestClient_Analyze_live` in `internal/docintel` calls the real Azure service and is skipped
  unless `DI_ENDPOINT` and `DI_KEY` are set in the environment (each run is billed to that
  resource). All other Document Intelligence tests use `httptest`.

## Commits and Releases

- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/)
  (`feat:`, `fix:`, `docs:`, `refactor:`, `test:`, `ci:`, `build:`, `chore:`, `!` for breaking
  changes). They drive [release-please](https://github.com/googleapis/release-please): it derives
  the next version and `CHANGELOG.md` from them. Do not edit `CHANGELOG.md` by hand.
- Run `make hooks` once: the `pre-commit` hook rejects unformatted staged Go files, the
  `commit-msg` hook rejects subjects that are not Conventional Commits.

## Quality Gates

`make check` must pass before you push; CI runs the same `make` targets.

| Gate | Target | Threshold / rule |
|------|--------|------------------|
| Formatting | `make fmt-check` | `golangci-lint fmt --diff` is empty |
| Lint | `make lint` | golangci-lint (`.golangci.yml`) clean for the host and `GOOS=windows` |
| Tests | `make test` | race detector, shuffled order, coverage profile `coverage.out` |
| Coverage | `make cover` | total ≥ 90 %, package ≥ 85 %, file ≥ 70 % (`.testcoverage.yml`) |
| Mutation | `make mutation` | efficacy ≥ 90 %, mutant coverage ≥ 90 % (`.gremlins.yaml`); slow, not in `check` |
| Modules | `make tidy-check` | `go mod tidy -diff` is empty |
| Modernization | `make fix-check` | `go fix -diff` is empty (host and windows) |
| Dead code | `make deadcode` | `deadcode -test` reports nothing (host and windows) |
| Cross builds | `make cross` | windows and darwin build, windows test binaries compile |
| Repository rules | `make policy-check` | no personal paths in tracked files; `ci.yml` keeps the jobs `lint`, `test`, `build` |
| Vulnerabilities | `make vuln` | govulncheck finds nothing |

Lower a threshold only with a reason in the pull request; prefer tests. `make fuzz` runs every
fuzz target for 10 s (CI does this too). To try a gate with other values without editing the
config, pass flags, e.g. `make cover COVERFLAGS=--threshold-total=80` or
`make mutation GREMLINSFLAGS=--threshold-efficacy=80`.

For Claude Code, `.claude/settings.json` adds hooks (`.claude/hooks/`): edited Go files are
formatted, Bash commands that mention the real data directory or run the CLI without
`--beleg-manager-data-directory` are blocked, and before Claude stops with changed Go files
`make quick` (build, vet, lint, tests) must pass. The hooks need `python3` (no `jq`).

## Continuous Integration

[`ci.yml`](.github/workflows/ci.yml) runs on pushes to any branch, pull requests, manually and
weekly (Monday 10:00 UTC):

| Job     | What it does                                                                                     |
|---------|--------------------------------------------------------------------------------------------------|
| `lint`  | golangci-lint for linux and `GOOS=windows` (pinned version, built with the Go from `go.mod`), `make tidy-check fix-check deadcode`, workflow contract and personal-path checks |
| `unit-tests` | `go test -shuffle=on` with coverage on Ubuntu (with `-race`) and Windows; JUnit summary via `go tool go-junit-report`; on Ubuntu also `make cover` and `make fuzz` |
| `test`  | gate job over the `unit-tests` matrix (the required status check)                                |
| `mutation` | `make mutation` (gremlins); not part of the `test` gate                                       |
| `sonar` | SonarQube Cloud analysis with the Ubuntu coverage; needs the `SONAR_TOKEN` secret, skipped for forks |
| `vuln`  | govulncheck                                                                                      |
| `build` | cross-compiles windows/amd64, windows/arm64, linux/amd64, darwin/arm64 and runs `goreleaser check` |

[`release-please.yml`](.github/workflows/release-please.yml) runs on pushes to `main`: release-please
maintains the release PR; merging it creates the tag and GitHub release, and the GoReleaser job then
attaches binaries, checksums, SBOMs and the build provenance attestation
([ADR 0006](docs/adr/0006-goreleaser-release-please-build-provenance.md)).
A release PR opened with the default `GITHUB_TOKEN` triggers no workflows and so gets no status
checks. To get them, create a GitHub App with *Contents* and *Pull requests* read/write
permission, install it on this repository, and set the repository variable
`RELEASE_APP_CLIENT_ID` and the secret `RELEASE_APP_PRIVATE_KEY`; the workflow then uses the
App's token.

Branch protection requires `test`, `lint`, `build` and `SonarCloud Code Analysis`; keep these job
names. All actions are pinned by commit SHA; Renovate keeps them, the Go modules and the tool
versions pinned in `ci.yml` and the `Makefile` up to date.
