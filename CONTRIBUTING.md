# Contributing

Thanks for your interest in Hermine! Issues and pull requests are welcome. For larger changes,
please open an issue first. How the code is organized is described in
[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md), key decisions in [docs/adr](docs/adr).

## Prerequisites

- **Go** in the version from [`go.mod`](go.mod). Any Go ≥ 1.21 with `GOTOOLCHAIN=auto` (the
  default) downloads it automatically; `go version` inside the repository shows the active one.
- **golangci-lint v2**, in the version pinned in `.github/workflows/ci.yml` (`GOLANGCI_LINT_VERSION`).
  Build it with the module's Go, otherwise it refuses to lint a newer module:

  ```shell
  GOTOOLCHAIN=go1.27.4 go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@<version>
  ```

- **govulncheck**: `go install golang.org/x/vuln/cmd/govulncheck@latest`.

## Commands

```shell
go build ./...                                    # build
GOOS=windows go build ./...                       # Windows is the main target; keep it compiling
go run . --help                                   # run the CLI

go test ./...                                     # all tests
go test -race ./...                               # with the race detector (needs cgo)
go test -run TestImporter_Run_belegManager ./internal/importer   # a single test
go test -fuzz=FuzzParseVATRate ./internal/docintel             # fuzzing (stop with Ctrl-C or -fuzztime=30s)

golangci-lint run                                 # lint, config in .golangci.yml
golangci-lint fmt                                 # format (gofumpt, goimports)
govulncheck ./...                                 # known vulnerabilities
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
- Keep the code formatted and lint-free (`golangci-lint fmt`, `golangci-lint run`) and add tests for
  behavior changes.

## Continuous Integration

[`ci.yml`](.github/workflows/ci.yml) runs on pushes to any branch, pull requests, manually and
weekly (Monday 10:00 UTC):

| Job     | What it does                                                                                     |
|---------|--------------------------------------------------------------------------------------------------|
| `lint`  | golangci-lint (pinned version, built with the Go from `go.mod`)                                   |
| `unit-tests` | `go test` with coverage on Ubuntu (with `-race`) and Windows; JUnit summary via `go tool go-junit-report` |
| `test`  | gate job over the `unit-tests` matrix (the required status check)                                |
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

All actions are pinned by commit SHA; Renovate keeps them, the Go modules and the pinned tool
versions up to date.
