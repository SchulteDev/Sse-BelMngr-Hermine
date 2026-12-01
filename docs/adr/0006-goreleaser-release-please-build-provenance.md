# 6. Releases with release-please, GoReleaser and build provenance

- Status: Accepted
- Date: 2026-12-01

## Context

Users of a Windows desktop tax app should not need a Go SDK to run Hermine. Releases were already
cut by release-please from Conventional Commits, but contained source code only. Users downloading
a binary that writes into their tax database should be able to check where it came from.

## Decision

- release-please (`.github/workflows/release-please.yml`, release type `go`) keeps owning versions,
  the release PR, `CHANGELOG.md`, the tag and the GitHub release notes.
- When a release is created, a GoReleaser job in the same workflow checks out the tag and attaches
  artifacts to the existing release (`mode: keep-existing`, own changelog disabled):
  `CGO_ENABLED=0`, `-trimpath` binaries for windows/linux/darwin × amd64/arm64 (zip on Windows,
  tar.gz elsewhere), a SHA-256 checksum file and an SPDX SBOM per archive (Syft). Version, commit
  and date are set via `-ldflags -X` and shown by `--version`.
- `actions/attest-build-provenance` signs SLSA build provenance for the archives and the checksum
  file; users verify with `gh attestation verify <file> --repo SchulteDev/Sse-BelMngr-Hermine`.
- The release job runs without a Go build cache; all actions are pinned by commit SHA.

## Consequences

- Installation is download and extract; `go install …@latest` keeps working.
- Commit messages must follow Conventional Commits; `CHANGELOG.md` is never edited by hand.
- Binaries are not code-signed or notarized, so Windows SmartScreen and macOS Gatekeeper may warn.
- CI runs `goreleaser check` so that a broken config is noticed before a release.
