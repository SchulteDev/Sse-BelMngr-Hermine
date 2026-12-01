# Contributing

Issues and pull requests are welcome; for larger changes, open an issue first. How the code works:
[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md); why: [docs/adr](docs/adr).

## Setup

- **Go** in the version from [`go.mod`](go.mod) (`GOTOOLCHAIN=auto`, the default, downloads it).
- **GNU make** and **bash** (on Windows: Git Bash); **python3** for the Claude Code hooks;
  **shellcheck** for `make shellcheck` (skipped with a hint if missing, always run in CI).
- `make tools` installs the linters and tools in the versions pinned in the [`Makefile`](Makefile)
  into `$(go env GOPATH)/bin` (put it on your PATH), built with the module's Go (a golangci-lint
  built with an older Go refuses this module).
- `make hooks` enables the git hooks in [`.githooks`](.githooks): `pre-commit` runs golangci-lint
  when Go files are staged, `commit-msg` enforces Conventional Commits, `pre-push` runs `make -j check` (plus
  `make mutation` after `git config hooks.mutation true`; skip once with `git push --no-verify`).
- Claude Code: install the `gopls-lsp@claude-plugins-official` plugin (needs `gopls` from
  `make tools`) and approve the project hooks. The LSP reminder hook also needs `node`.

## Commands

`make help` lists the targets; `make check` (the default) is the definition of done.

```shell
make fmt                                                        # format
go run . --help                                                 # run the CLI
go test -run TestImporter_Run_belegManager ./internal/importer  # a single test
go test -fuzz=FuzzParseVATRate ./internal/docintel              # fuzz until Ctrl-C
```

When you run the binary, always pass `--beleg-manager-data-directory` pointing to a **copy** of the
test database in a temporary directory, never to real BelegManager data.

## Tests and Test Data

- **Never use real BelegManager data** in tests, fixtures, issues or pull requests: it contains tax
  receipts and personal data.
- Database tests copy `internal/belegmanager/testdata/BelegManager_empty.db4` (empty, supported
  schema) into `t.TempDir()` with the helpers in `internal/belegmanager/bmtest`; never write into
  `testdata/`.
- `TestClient_Analyze_live` (`internal/docintel`) calls the real Azure service, billed to your
  resource, and runs only if `DI_ENDPOINT` and `DI_KEY` are set in the environment. All other tests
  run offline.

## Quality Gates

- CI ([`ci.yml`](.github/workflows/ci.yml)) runs on pushes to `main`, pull requests and weekly. Its
  jobs call the same `make` targets, plus mutation testing and the SonarQube Cloud analysis.
- Thresholds live in [`.testcoverage.yml`](.testcoverage.yml) and [`.gremlins.yaml`](.gremlins.yaml),
  lint rules in [`.golangci.yml`](.golangci.yml) (a `Sonar go:S…` comment names the SonarQube rule a
  setting mirrors). Thresholds only go up; to experiment, pass flags, e.g.
  `make cover COVERFLAGS=--threshold-total=80`.
- SonarQube Cloud analyses `main` and pull requests in CI. Agents read the result through the
  read-only [SonarQube MCP server](https://github.com/SonarSource/sonarqube-mcp-server); set it up
  once per user with a personal [token](https://sonarcloud.io/account/security) (`docker` works in
  place of `podman`). The token lands in your user config (`~/.claude.json`), never in this
  repository:

  ```shell
  read -rsp 'SonarQube Cloud token: ' SONARQUBE_TOKEN; echo
  claude mcp add --scope user sonarqube \
    --env SONARQUBE_TOKEN="$SONARQUBE_TOKEN" --env SONARQUBE_ORG=schultedev \
    --env SONARQUBE_TOOLSETS=issues,quality-gates,measures,security-hotspots \
    --env SONARQUBE_READ_ONLY=true \
    -- podman run --init --pull=always -i --rm -e SONARQUBE_TOKEN -e SONARQUBE_ORG \
    -e SONARQUBE_TOOLSETS -e SONARQUBE_READ_ONLY docker.io/sonarsource/sonarqube-mcp
  ```
- `make secrets` ([gitleaks](https://github.com/gitleaks/gitleaks), rules in
  [`.gitleaks.toml`](.gitleaks.toml)) fails on secrets and personal home directories in commits and
  changes; write paths with the placeholders `/home/max/` or `C:\Users\<you>\`.
- Branch protection requires the CI jobs `test`, `lint`, `build` and `SonarCloud Code Analysis`;
  keep these job names (`make policy-check` guards the first three).

## Claude Code Hooks

[`.claude/settings.json`](.claude/settings.json) wires the hooks in `.claude/hooks/`:

- Bash commands mentioning the real data directory are blocked; its `env` points the default data
  directory and import glob to a non-existent path, so a run without explicit flags fails.
- After a Go edit: format the file and lint its package. Before Claude stops with changed Go files:
  `make quick` must pass.
- Reminders to navigate with gopls (LSP) and to check SonarQube Cloud after a push.

## Engineering Philosophy

- **Pathfinder**: leave the code you touch a bit better than you found it.
- **YAGNI and KISS**: build what is needed now, in the simplest way. No backward-compatibility shims
  for a CLI with one data format; delete dead code instead of commenting it out.
- **Guard what you fix**: a fixed review or SonarQube finding that can recur gets a guard in the same
  change: a lint setting (forbidigo, depguard, …) or a test.
- **Comments**: none by default. Write one only where its absence invites a wrong edit, and say
  *why* in one line. History belongs in commit messages.
- **Source stands alone**: code and its comments do not reference `*.md` files.
- **Documentation**: one place per fact, describing `main`. Point to the file that holds a value
  (`Makefile`, `.golangci.yml`, `ci.yml`, …) instead of repeating it.
- **Nothing repo-specific in agent memory**: facts about this repository go into its docs, where
  every contributor and agent sees them.

## Commits and Releases

- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/).
  [release-please](https://github.com/googleapis/release-please) derives the next version and
  `CHANGELOG.md` from them; never edit `CHANGELOG.md` by hand.
- Merging the release PR ([`release-please.yml`](.github/workflows/release-please.yml)) tags the
  release; GoReleaser ([`.goreleaser.yaml`](.goreleaser.yaml)) then attaches binaries, checksums,
  SBOMs and build provenance ([ADR 0006](docs/adr/0006-goreleaser-release-please-build-provenance.md)).
- A release PR opened with the default `GITHUB_TOKEN` gets no status checks. To get them, install a
  GitHub App with *Contents* and *Pull requests* read/write on this repository and set the
  repository variable `RELEASE_APP_CLIENT_ID` and the secret `RELEASE_APP_PRIVATE_KEY`.
- GitHub Actions are pinned by commit SHA; Renovate updates them, the Go modules and the tool
  versions in the `Makefile`.
