# Contributing

Issues and pull requests are welcome; for larger changes, open an issue first. All docs are listed
in the [README](README.md#documentation).

## Setup

- **Go** in the version from [`go.mod`](go.mod) (`GOTOOLCHAIN=auto`, the default, downloads it) is
  all the checks need: [mage](https://magefile.org) runs the tasks in [`magefiles`](magefiles), and
  `go tool` builds and runs the tools pinned in [`tools/go.mod`](tools/go.mod). Optional: **bash**
  for the hooks (on Windows: Git Bash), **python3** and **node** for the Claude Code hooks,
  **shellcheck** for `go tool mage shellcheck` (skipped with a hint if missing, always run in CI).
- Once, for editors: `go install -modfile=tools/go.mod tool && go install -modfile=tools/gopls/go.mod tool`
  installs the tools and gopls into `$(go env GOPATH)/bin` (put it on your PATH).
- **Editor**: for the live feedback the agent hooks give, GoLand (JetBrains): enable the golangci-lint
  integration with the repository's `.golangci.yml` and gofumpt formatting on save; other editors:
  gopls with `gofumpt` and golangci-lint.
- `go tool mage hooks` enables the git hooks in [`.githooks`](.githooks): `pre-commit` runs
  golangci-lint when Go files are staged, `commit-msg` enforces Conventional Commits, `pre-push` runs
  `go tool mage` (plus `go tool mage mutation` after `git config hooks.mutation true`; skip once with
  `git push --no-verify`). Mutation testing runs in CI.
- Claude Code: install the `gopls-lsp@claude-plugins-official` plugin (needs `gopls`, see above) and
  approve the project hooks; what they do: [`CLAUDE.md`](CLAUDE.md).

## Commands

`go tool mage -l` lists the targets; `go tool mage` (= `check`) is the definition of done.

```shell
go tool mage fmt                                                # format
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
  resource, and runs only if `DI_ENDPOINT` and `DI_KEY` are set in the environment (it does not read
  `.env`). All other tests run offline.
- BelegManager owns the database schema: write rows exactly the way the app does
  ([data model](docs/ARCHITECTURE.md#belegmanager-data-model-as-used)).
- Windows tests run only in CI (`go tool mage cross` just compiles them). Provoke errors portably, e.g. with a
  name escaping `os.Root` such as `../x`, and put OS-specific tests into `_unix_test.go` /
  `_windows_test.go`.

## Quality Gates

- CI ([`ci.yml`](.github/workflows/ci.yml)) runs on pushes to `main`, pull requests and weekly. Its
  jobs call the same mage targets, plus mutation testing, the SonarQube Cloud analysis and
  `goreleaser check` (with the latest GoReleaser v2, not pinned).
- Thresholds live in [`.testcoverage.yml`](.testcoverage.yml) and [`.gremlins.yaml`](.gremlins.yaml),
  lint rules in [`.golangci.yml`](.golangci.yml) (a `Sonar go:S…` comment names the SonarQube rule a
  setting mirrors). Thresholds only go up: write tests instead of lowering one or adding an
  exclusion. To experiment, run a tool with other flags, e.g. after `go tool mage test`:
  `go tool -modfile=tools/go.mod go-test-coverage --config=.testcoverage.yml --threshold-total=80`.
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
- `go tool mage secrets` ([gitleaks](https://github.com/gitleaks/gitleaks), rules in
  [`.gitleaks.toml`](.gitleaks.toml)) fails on secrets and personal home directories in commits and
  changes; write paths with the placeholders `/home/max/` or `C:\Users\<you>\`.
- Branch protection requires the CI jobs `test`, `lint`, `build` and `SonarCloud Code Analysis`;
  keep these job names (`go tool mage policyCheck` guards the first three).

## Engineering Philosophy

- **Pathfinder**: leave the code you touch a bit better than you found it.
- **YAGNI and KISS**: build what is needed now, in the simplest way. No backward-compatibility shims
  for a CLI with one data format; delete dead code instead of commenting it out.
- **Guard what you fix**: a fixed review or SonarQube finding that can recur gets a guard in the same
  change: a lint setting (forbidigo, depguard, …) or a test.
- **Comments**: none by default. Write one only where its absence invites a wrong edit, and say
  *why* in one line. History belongs in commit messages.
- **Source stands alone**: code and its comments do not reference `*.md` files.
- **Documentation**: concise and specific, one place per fact, describing `main`. Point to the file
  that holds a value (`tools/go.mod`, `.golangci.yml`, `ci.yml`, …) instead of repeating it. A new
  doc gets a line in the README's documentation list.
- **Nothing repo-specific in agent memory**: facts about this repository go into its docs, where
  every contributor and agent sees them.

## Commits and Releases

- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/).
  [release-please](https://github.com/googleapis/release-please) derives the next version and
  `CHANGELOG.md` from them; never edit `CHANGELOG.md` by hand.
- Merging the release PR ([`release-please.yml`](.github/workflows/release-please.yml)) tags the
  release; GoReleaser ([`.goreleaser.yaml`](.goreleaser.yaml)) then attaches binaries, checksums,
  SBOMs and build provenance.
- A release PR opened with the default `GITHUB_TOKEN` gets no status checks. To get them, install a
  GitHub App with *Contents* and *Pull requests* read/write on this repository and set the
  repository variable `RELEASE_APP_CLIENT_ID` and the secret `RELEASE_APP_PRIVATE_KEY`.
- GitHub Actions are pinned by commit SHA; Renovate updates them and the Go modules, including the
  tools in `tools/`.
