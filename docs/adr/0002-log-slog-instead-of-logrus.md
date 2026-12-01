# 2. `log/slog` instead of logrus

- Status: Accepted
- Date: 2026-12-01

## Context

Hermine logged with logrus, which is in maintenance mode, and logged errors in every layer, so one
failure appeared several times.

## Decision

Use the standard library's `log/slog` with a text handler on stdout. The logger travels in the
`context.Context` (`internal/logctx`) and carries `file` and `document` attributes per import.
Errors are wrapped with `%w` and logged once at a boundary: per file in the importer, fatal errors by
Cobra. `--log-level` keeps the logrus names (`trace` is a custom level below `debug`; `fatal` and
`panic` act as `error`).

## Consequences

- One dependency less; structured attributes stay.
- Each error is logged once, with the file it belongs to.
- Code below the boundaries must not log the errors it returns.
- The console format is slog's `time=… level=… msg=…`; the CSV import log is the stable output.
