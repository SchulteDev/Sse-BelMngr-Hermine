#!/usr/bin/env bash
# PreToolUse hook (Bash): blocks (exit 2) any call whose payload mentions the real data directory
# "BelegManager-Daten", case-insensitively. It matches the raw JSON instead of extracting the command,
# so it needs no python3 and fails closed. Running the CLI with the default data directory is
# prevented by the `env` in .claude/settings.json, which points the defaults to a directory that does
# not exist.
set -uo pipefail

# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
hook_input

if grep -qi 'BelegManager-Daten' <<<"$HOOK_INPUT"; then
	echo "Blocked by .claude/hooks/guard-bash.sh: the command mentions the real BelegManager data directory (BelegManager-Daten). Never read or write it; work on a copy of internal/belegmanager/testdata/BelegManager_empty.db4 in a temporary directory. To search the code for the name, use the Grep tool." >&2
	exit 2
fi
exit 0
