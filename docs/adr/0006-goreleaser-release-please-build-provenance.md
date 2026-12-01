# 6. Releases with release-please, GoReleaser and build provenance

- Status: Accepted
- Date: 2026-12-01

## Context

Users of a Windows desktop tax app should not need a Go SDK to run Hermine, and should be able to
check where a binary that writes into their tax database came from. release-please already cut
releases from Conventional Commits, with source code only.

## Decision

- release-please keeps owning versions, the release PR, `CHANGELOG.md`, the tag and the release
  notes (`.github/workflows/release-please.yml`).
- When a release is created, a GoReleaser job in the same workflow attaches archives, a checksum
  file and SBOMs to it without touching the notes (`.goreleaser.yaml`); `--version` shows the
  version, commit and date set via `-ldflags -X`.
- `actions/attest-build-provenance` signs SLSA build provenance for the archives and checksums.
- The release job runs without a Go build cache; actions are pinned by commit SHA.

## Consequences

- Installation is download and extract; `go install …@latest` keeps working.
- `CHANGELOG.md` is never edited by hand; commit messages must follow Conventional Commits.
- Binaries are not code-signed or notarized, so SmartScreen and Gatekeeper may warn.
- CI runs `goreleaser check`, so a broken config shows before a release.
