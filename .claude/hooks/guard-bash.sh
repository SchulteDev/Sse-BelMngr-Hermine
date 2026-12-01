#!/usr/bin/env bash
# PreToolUse hook (Bash): blocks (exit 2) any command mentioning the real data directory
# "BelegManager-Daten". Running the CLI with the default data directory is prevented by the `env` in
# .claude/settings.json, which points the defaults to a directory that does not exist.
set -uo pipefail

# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
hook_input

cmd=$(json_get .tool_input.command) || exit 0
if grep -qi 'BelegManager-Daten' <<<"$cmd"; then
	echo "Blocked by .claude/hooks/guard-bash.sh: the command mentions the real BelegManager data directory (BelegManager-Daten). Never read or write it; work on a copy of internal/belegmanager/testdata/BelegManager_empty.db4 in a temporary directory. To search the code for the name, use the Grep tool." >&2
	exit 2
fi
exit 0
