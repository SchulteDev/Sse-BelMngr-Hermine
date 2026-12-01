# CLAUDE.md

Go CLI that analyzes local invoice files with Azure AI Document Intelligence and writes the results
into the SQLite database of the desktop app "SteuerSparErklärung BelegManager".

## Read first

- [`CONTRIBUTING.md`](CONTRIBUTING.md) before the first change of a session: commands, definition of
  done (`go tool mage`), tests and test data, quality gates, engineering philosophy, commits.
- The other docs are indexed in [`README.md`](README.md#documentation): read the matching one before
  changing that area, the ADRs before reversing a decision.

## Workflow

- Work on `main` directly: commit and push there; branches and pull requests only when asked.
- The main session plans, reviews and pushes; it delegates coding tasks (code, tests, tooling) to
  subagents with a brief naming scope, files and `go tool mage` as the done criterion. A subagent
  carries out its brief itself.

## Real data

The maintainer's BelegManager data directory holds tax receipts. Work only on copies of
`internal/belegmanager/testdata/BelegManager_empty.db4` in a temporary directory, and run the binary
with `--beleg-manager-data-directory <that directory>`. Guards in
[`.claude/settings.json`](.claude/settings.json): Read/Edit of the data directories is denied, Bash
commands naming `BelegManager-Daten` are blocked, and its `env` points the CLI defaults to a
non-existent path, so a run without the flag fails.

## Hooks

[`.claude/hooks/`](.claude/hooks) feed results back; act on them in the same turn:

- After a Go edit, the file is formatted and its package linted; fix the reported findings.
- Before you stop with changed Go files, `go tool mage quick` must pass. The Stop hook blocks once with the
  failure, then lets you stop: fix it, do not stop again.
- After `git push`, once CI has finished: check SonarQube Cloud with the sonarqube MCP tools
  (project key in `sonar-project.properties`, setup in CONTRIBUTING.md), or on sonarcloud.io if
  they are missing. Fix new issues and guard them.

## Code navigation (gopls)

- Symbols (definition, references, hover, call hierarchy, workspace symbols, renames): the LSP tool.
  Text in comments, strings and config: Grep.
- findReferences finds, Grep proves: delete a symbol as unused only after Grep confirms it.
- A broken or missing LSP is a finding: say so, then fall back to Grep.

## Agent skills

### Issue tracker

Issues live in GitHub Issues of SchulteDev/Sse-BelMngr-Hermine, managed with `gh`. See
`docs/agents/issue-tracker.md`.

### Triage labels

The five default labels: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`,
`wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: `GLOSSARY.md` at the repo root (created when first needed) and `docs/adr/`. See
`docs/agents/domain.md`.
