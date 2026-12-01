# 2. `log/slog` instead of logrus

- Status: Accepted
- Date: 2026-12-01

## Context

Hermine logged with logrus, which is in maintenance mode. Errors were logged and returned in every
layer, so the same failure appeared three to four times.

## Decision

Use the standard library's `log/slog` with a `TextHandler` on stdout. The logger travels in the
`context.Context` (`internal/logctx`) and is enriched with `file` and `document` attributes per
import. Errors are wrapped with `%w` and logged once at a boundary: per file in the importer, at the
top by Cobra for fatal errors. `--log-level` keeps accepting the logrus names (`trace` maps to a
custom level below `debug`, `fatal` and `panic` to `error`).

## Consequences

- One dependency less; structured attributes stay.
- Each error is logged exactly once, with the file it belongs to.
- The text output format changed (`time=… level=… msg=…`), which matters only to someone parsing
  the console output; the CSV import log is unchanged.
- Code below the boundaries must not log errors it returns.
