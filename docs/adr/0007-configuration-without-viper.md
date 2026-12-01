# 7. Configuration without viper

- Status: Accepted
- Date: 2026-12-01

## Context

The options could be set as flags, environment variables (also from a `.env` file in the working
directory) or in a config file given with `--config`/`-c` (YAML, JSON, TOML, … via
[viper](https://github.com/spf13/viper)). Viper was used only to let environment variables and that
file override flag defaults, yet it accounted for about two thirds of the third-party packages linked
into the binary (74 before, 42 after this change), each one more to keep updated and to scan for
vulnerabilities (e.g. `golang.org/x/text` came in only through viper). The `.env` file, loaded by the
dependency-free godotenv, already persists settings across runs, and the README recommends it for
the key anyway.

## Decision

Remove viper and the config file option. After loading `.env`, `PreRunE` visits the options; every
option not given on the command line whose environment variable (flag name upper-cased, `-` → `_`,
e.g. `DI_KEY`) is set and non-empty is set to that value with `FlagSet.Set`.

- Precedence: flag > environment variable (variables already in the environment win over `.env`) >
  default.
- An empty environment variable counts as not set, as it did with viper.
- `FlagSet.Set` marks the flag as changed, so the required `--di-key`/`--di-endpoint` can still be
  satisfied from the environment (cobra checks required flags after `PreRunE`).
- Invalid values are collected with `errors.Join` and reported together; valid ones are applied.

## Consequences

- Breaking change: `--config`/`-c` no longer works; users move the keys of their config file into
  `.env` as `KEY=value` lines with the environment variable names.
- About 30 fewer linked packages: smaller binary, fewer dependency updates and less vulnerability
  surface.
- The configuration code is about 20 lines without reflection or type conversion of its own; parsing
  stays in pflag, so a value is parsed the same way as flag or as environment variable.
- No hierarchical or per-user config file; a `.env` is per working directory.

## Update 2026-12

The hidden `--config`/`-c` flag that failed with a pointer to `.env` was removed; cobra now reports
"unknown flag: --config", and the README names the replacement. Only the options themselves are
read from the environment, so `--help` and `--version` never are.
