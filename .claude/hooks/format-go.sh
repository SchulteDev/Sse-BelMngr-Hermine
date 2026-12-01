#!/usr/bin/env bash
# PostToolUse hook (Edit|Write|MultiEdit): formats an edited Go file of this repository with
# `golangci-lint fmt`, then runs `golangci-lint run` (which includes go vet) on the file's package
# and hands findings to Claude as additionalContext (at most 40 lines). Never blocks. golangci-lint
# comes from tools/go.mod via `go tool`.
set -uo pipefail

# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
hook_input

file=$(json_get .tool_input.file_path) || exit 0
case "$file" in
*.go) ;;
*) exit 0 ;;
esac
[[ -f $file ]] || exit 0

project=${CLAUDE_PROJECT_DIR:-$(git -C "$(dirname "$file")" rev-parse --show-toplevel 2>/dev/null)}
[[ -n $project ]] || exit 0
project=$(realpath "$project")
# Only files inside this repository; .golangci.yml is resolved from there.
file=$(realpath "$file")
case "$file" in
"$project"/*) ;;
*) exit 0 ;;
esac

cd "$project" || exit 0
lint=(go tool -modfile=tools/go.mod golangci-lint)
if ! out=$("${lint[@]}" fmt "$file" 2>&1); then
	echo "format-go hook: golangci-lint fmt failed for $file:" >&2
	echo "$out" >&2
fi

pkg=./$(dirname "${file#"$project"/}")
# The magefiles build only with the "mage" tag and are not linted.
[[ $pkg == ./magefiles ]] && exit 0
limit=()
command -v timeout >/dev/null 2>&1 && limit=(timeout 30)
findings=$("${limit[@]}" "${lint[@]}" run --allow-parallel-runners --show-stats=false "$pkg" 2>&1)
[[ -n $findings ]] || exit 0

lines=$(wc -l <<<"$findings")
(( lines <= 40 )) || findings="$(head -n 40 <<<"$findings")
... $((lines - 40)) more lines; run: ${lint[*]} run $pkg"
emit_context PostToolUse "golangci-lint findings in $pkg after editing $file. Fix them now (or say why one is a false positive):
$findings"
exit 0
