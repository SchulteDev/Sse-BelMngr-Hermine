#!/usr/bin/env bash
# Stop hook: when Go files differ from HEAD, runs the fast gate (`go tool mage quick`: lint, tests)
# before Claude may finish. On failure it exits 2 with the tail of the output, so Claude has to fix
# the problem first. The full gate is `go tool mage`.
set -uo pipefail

# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
hook_input

# Already continuing because of this hook: do not loop.
[[ $(json_get .stop_hook_active) == true ]] && exit 0

cd "${CLAUDE_PROJECT_DIR:-$(git rev-parse --show-toplevel 2>/dev/null || pwd)}" || exit 0
[[ -n $(git status --porcelain -- '*.go' go.mod go.sum 2>/dev/null) ]] || exit 0

if ! command -v go >/dev/null 2>&1; then
	echo "stop-gate hook: go not found, quality gate skipped" >&2
	exit 0
fi

if ! out=$(go tool mage quick 2>&1); then
	{
		echo "Quality gate failed (go tool mage quick): fix this before finishing. Last lines:"
		tail -n 40 <<<"$out"
	} >&2
	exit 2
fi
exit 0
