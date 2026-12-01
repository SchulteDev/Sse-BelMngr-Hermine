# 7. Configuration without viper

- Status: Accepted
- Date: 2026-12-01

## Context

Options could be set as flags, environment variables (also from a `.env` file) or in a config file
given with `--config` ([viper](https://github.com/spf13/viper)). Viper was used only to let the
environment and that file override flag defaults, yet it brought in about two thirds of the
binary's third-party packages. The dependency-free `.env` loading (godotenv) already persists
settings across runs.

## Decision

Remove viper and the config file. After loading `.env`, `PreRunE` sets every option not given on the
command line from its non-empty environment variable (flag name upper-cased, `-` → `_`) with
`FlagSet.Set`.

- Precedence: flag > environment variable (the real environment wins over `.env`) > default.
- `FlagSet.Set` marks the flag as changed, so the required `--di-key`/`--di-endpoint` can come from
  the environment.
- Invalid values are reported together with `errors.Join`.

## Consequences

- Breaking: `--config` is an unknown flag; users move its settings into `.env`.
- Fewer linked packages: smaller binary, fewer updates, less vulnerability surface.
- Parsing stays in pflag, so a value is parsed the same way as flag or as environment variable.
- No per-user config file; a `.env` is per working directory.
