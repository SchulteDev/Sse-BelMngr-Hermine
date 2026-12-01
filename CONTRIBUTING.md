# Contributing

Thanks for your interest in Hermine! Issues and pull requests are welcome. For larger changes,
please open an issue first. How the code is organized is described in
[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md), key decisions in [docs/adr](docs/adr).

## Prerequisites

- **Go** in the version from [`go.mod`](go.mod). Any Go ≥ 1.21 with `GOTOOLCHAIN=auto` (the
  default) downloads it automatically; `go version` inside the repository shows the active one.
- **GNU make** and **bash** (on Windows: Git Bash).
- **python3** for `make sonar`, `make test-hooks` and the Claude Code hooks.
- The tools from `make tools` (see below), built with the module's Go: a golangci-lint built with
  an older Go refuses this module.

## Commands

```shell
make help                                         # list all targets
make check                                        # definition of done
make fmt                                          # format (gofumpt, goimports)
make sonar                                        # SonarQube Cloud findings, after CI ran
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
  with the supported schema (version 22003). Tests copy it into `t.TempDir()` and work on the copy
  (helpers for all packages' tests: `internal/belegmanager/bmtest`);
  never modify the fixture or write into `testdata/`.
- `TestClient_Analyze_live` in `internal/docintel` calls the real Azure service and is skipped
  unless `DI_ENDPOINT` and `DI_KEY` are set in the environment (each run is billed to that
  resource). All other Document Intelligence tests use `httptest`.

## Local Setup (once)

- `make tools`: golangci-lint, govulncheck, gremlins and gopls in the versions pinned in the
  `Makefile`.
- `make hooks`: git hooks from `.githooks`. `pre-commit` runs golangci-lint (formatting
  included), `commit-msg` enforces Conventional Commits, `pre-push` runs `make -j check`
  (plus `make mutation` after `git config hooks.mutation true`; skip once with
  `git push --no-verify`).
- Claude Code: run `/plugin install gopls-lsp@claude-plugins-official` (the project enables it;
  it needs `gopls` on the `PATH`) and approve the project hooks when Claude Code asks. The hooks
  need `python3`; the LSP reminder also needs `node` and stays silent without it.
- Optional, SonarQube MCP server for Claude Code (user scope, read-only, so no token lands in the
  repository; the token is a SonarQube Cloud user token):

  ```shell
  claude mcp add sonarqube --scope user \
    --env SONARQUBE_TOKEN=<token> --env SONARQUBE_ORG=schultedev \
    --env SONARQUBE_TOOLSETS=analysis,issues,quality-gates,measures --env SONARQUBE_READ_ONLY=true \
    -- docker run --init --pull=always -i --rm -e SONARQUBE_TOKEN -e SONARQUBE_ORG \
       -e SONARQUBE_TOOLSETS -e SONARQUBE_READ_ONLY sonarsource/sonarqube-mcp
  ```

## Commits and Releases

- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/). They drive
  [release-please](https://github.com/googleapis/release-please), which derives the next version
  and `CHANGELOG.md`; do not edit `CHANGELOG.md` by hand.

## Quality Gates

- `make check` is the definition of done; `pre-push` runs it and CI runs the same targets
  (`make help` lists them). `make mutation` is slow and a separate CI job.
- Thresholds live in `.testcoverage.yml` and `.gremlins.yaml`, lint rules in `.golangci.yml`
  (a `Sonar go:S…` comment names the SonarQube rule a setting mirrors). Thresholds only go up;
  to try other values, pass flags, e.g. `make cover COVERFLAGS=--threshold-total=80`.
- `make sonar` shows SonarQube Cloud's quality gate, issues and hotspots once CI has analysed
  `main` (`make sonar PR=<number>` for a pull request; the plan analyses no other branches).
- `make test-hooks` tests the Claude Code hooks (part of `make check`).

## Agent Sensors (Claude Code)

`.claude/settings.json` wires the hooks in `.claude/hooks/`:

- Bash commands that mention the real data directory are blocked; its `env` points the data
  directory and the import glob to a non-existent path, so a CLI run without explicit flags fails.
- After each edit of a `.go` file: format it, run golangci-lint on its package and hand the
  findings to Claude.
- LSP reminders (session start, subagents, Go edits until the first LSP call) to navigate with
  gopls.
- After a `git push`: reminder to run `make sonar` once CI has finished.
- Before Claude stops with changed Go files, `make quick` must pass.

## Engineering Philosophy

- **Pathfinder**: leave the code you touch a bit better than you found it.
- **YAGNI and KISS**: build what is needed now, in the simplest way. No backward-compatibility
  shims for a CLI with one data format; delete dead code instead of commenting it out (git keeps
  the history).
- **Guard what you fix**: a fixed review or SonarQube finding that can recur gets a guard in the
  same change: a lint setting (forbidigo, depguard, …) or a test.
- **Comments**: none by default. Write one only where its absence invites a wrong edit, and say
  *why* in one line. History belongs in commit messages.
- **Source stands alone**: code and its comments do not reference `*.md` files.
- **Documentation**: concise and specific to this repository, describing `main`. Point to the file
  that holds a value (`Makefile`, `.golangci.yml`, `ci.yml`, …) instead of repeating it.
- **Nothing repo-specific in agent memory**: facts about this repository go into its docs
  (`CLAUDE.md`, this file, `docs/`), where every contributor and agent sees them.

## Continuous Integration

- [`ci.yml`](.github/workflows/ci.yml) runs the `make` targets on pushes to `main`, pull requests
  and weekly, plus the SonarQube Cloud analysis (needs the `SONAR_TOKEN` secret; automatic analysis
  must be off in SonarQube Cloud).
- Branch protection requires `test`, `lint`, `build` and `SonarCloud Code Analysis`; keep these
  job names (`make policy-check` guards the first three).
- [`release-please.yml`](.github/workflows/release-please.yml) maintains the release PR; merging it
  tags the release, and GoReleaser attaches binaries, checksums, SBOMs and the build provenance
  attestation ([ADR 0006](docs/adr/0006-goreleaser-release-please-build-provenance.md)).
- A release PR opened with the default `GITHUB_TOKEN` gets no status checks. To get them, install
  a GitHub App with *Contents* and *Pull requests* read/write on this repository and set the
  repository variable `RELEASE_APP_CLIENT_ID` and the secret `RELEASE_APP_PRIVATE_KEY`.
- Actions are pinned by commit SHA; Renovate updates them, the Go modules and the tool versions.
