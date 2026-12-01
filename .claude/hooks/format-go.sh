#!/usr/bin/env bash
# PostToolUse hook (Edit|Write|MultiEdit): formats an edited Go file of this repository with
# `golangci-lint fmt` (gofumpt + goimports, config from .golangci.yml). Never blocks.
set -uo pipefail

# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
hook_input

file=$(json_get .tool_input.file_path) || exit 0
case "$file" in
*.go) ;;
*) exit 0 ;;
esac
[ -f "$file" ] || exit 0

project=${CLAUDE_PROJECT_DIR:-$(git -C "$(dirname "$file")" rev-parse --show-toplevel 2>/dev/null)}
[ -n "$project" ] || exit 0
# Only files inside this repository; .golangci.yml is resolved from there.
case "$(realpath "$file")" in
"$(realpath "$project")"/*) ;;
*) exit 0 ;;
esac

if ! command -v golangci-lint >/dev/null 2>&1; then
	echo "format-go hook: golangci-lint not found, $file not formatted (see CONTRIBUTING.md)" >&2
	exit 0
fi

cd "$project" || exit 0
if ! out=$(golangci-lint fmt "$file" 2>&1); then
	echo "format-go hook: golangci-lint fmt failed for $file:" >&2
	echo "$out" >&2
fi
exit 0
