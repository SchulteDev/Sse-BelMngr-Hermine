#!/usr/bin/env bash
# PostToolUse hook (Edit|Write|MultiEdit): formats an edited Go file of this repository with
# `golangci-lint fmt`, then runs `go vet` and `golangci-lint run` on the file's package and hands
# findings to Claude as additionalContext (at most 40 lines). Never blocks.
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
project=$(realpath "$project")
# Only files inside this repository; .golangci.yml is resolved from there.
file=$(realpath "$file")
case "$file" in
"$project"/*) ;;
*) exit 0 ;;
esac

if ! command -v golangci-lint >/dev/null 2>&1; then
	echo "format-go hook: golangci-lint not found, $file not formatted or linted (see CONTRIBUTING.md)" >&2
	exit 0
fi

cd "$project" || exit 0
if ! out=$(golangci-lint fmt "$file" 2>&1); then
	echo "format-go hook: golangci-lint fmt failed for $file:" >&2
	echo "$out" >&2
fi

pkg=./$(dirname "${file#"$project"/}")
limit=()
command -v timeout >/dev/null 2>&1 && limit=(timeout 30)
findings=$(
	"${limit[@]}" go vet "$pkg" 2>&1 | grep -v '^#'
	"${limit[@]}" golangci-lint run --allow-parallel-runners --show-stats=false "$pkg" 2>&1
)
[ -n "$findings" ] || exit 0

lines=$(wc -l <<<"$findings")
[ "$lines" -le 40 ] || findings="$(head -n 40 <<<"$findings")
... $((lines - 40)) more lines; run: golangci-lint run $pkg"
emit_context PostToolUse "go vet / golangci-lint findings in $pkg after editing $file. Fix them now (or say why one is a false positive):
$findings"
exit 0
