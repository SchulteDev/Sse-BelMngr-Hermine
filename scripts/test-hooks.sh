#!/usr/bin/env bash
# Pipe tests for the Claude Code hooks in .claude/hooks: feeds each hook a payload on stdin and
# checks exit code and output: the blocking hooks in detail, the advisory ones with a smoke test.
# Needs bash, python3, go and golangci-lint; the LSP nudge test also needs node (skipped without).
set -uo pipefail

root=$(git rev-parse --show-toplevel)
hooks=$root/.claude/hooks
# shellcheck source=../.claude/hooks/lib.sh
. "$hooks/lib.sh"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
failures=0

pass() { echo "ok   - $1"; }
fail() {
	echo "FAIL - $1" >&2
	failures=$((failures + 1))
}

# json KEY=VALUE... builds a payload; a dotted key nests (tool_input.command=...), true/false stay booleans.
json() {
	python3 -c '
import json, sys
payload = {}
for arg in sys.argv[1:]:
    key, value = arg.split("=", 1)
    *parents, leaf = key.split(".")
    node = payload
    for parent in parents:
        node = node.setdefault(parent, {})
    node[leaf] = {"true": True, "false": False}.get(value, value)
print(json.dumps(payload))
' "$@"
}

# context prints the additionalContext of a hook's JSON output (empty if there is none).
context() {
	python3 -c '
import json, sys
text = sys.stdin.read().strip()
print(json.loads(text)["hookSpecificOutput"]["additionalContext"] if text else "")
'
}

# run HOOK PAYLOAD [ARGS...]: sets $rc, $out (stdout) and $err (stderr).
run() {
	local hook=$1 payload=$2
	shift 2
	out=$(printf '%s' "$payload" | "$hook" "$@" 2>"$tmp/stderr")
	rc=$?
	err=$(cat "$tmp/stderr")
}

expect() { # expect NAME CONDITION...
	local name=$1
	shift
	if "$@"; then pass "$name"; else fail "$name (rc=$rc, stdout=${out:0:300}, stderr=${err:0:300})"; fi
}
contains() {
	local haystack=$1 needle=$2
	[[ $haystack == *"$needle"* ]]
}

echo "# guard-bash.sh"
run "$hooks/guard-bash.sh" "$(json tool_input.command="ls ~/Dokumente/BelegManager-Daten")"
expect "blocks a command mentioning the real data directory" test "$rc" -eq 2
run "$hooks/guard-bash.sh" "$(json tool_input.command="go run . --help")"
expect "allows other commands" test "$rc" -eq 0

echo "# format-go.sh"
module=$tmp/module
mkdir -p "$module/internal/pkg"
sed -n '/^go /p' "$root/go.mod" | {
	echo "module example.com/hooktest"
	cat
} >"$module/go.mod"
cp "$root/.golangci.yml" "$module/"
printf 'package pkg\n\n// Clean is fine.\nfunc Clean() int {\n        return 1\n}\n' >"$module/internal/pkg/clean.go"
CLAUDE_PROJECT_DIR=$module run "$hooks/format-go.sh" "$(json tool_input.file_path="$module/internal/pkg/clean.go")"
expect "formats an edited file" grep -q $'^\treturn 1$' "$module/internal/pkg/clean.go"
expect "is quiet without findings" test "$rc" -eq 0 -a -z "$out"
printf 'package pkg\n\nimport "fmt"\n\n// Loud prints.\nfunc Loud() {\n\tfmt.Println("x")\n}\n' >"$module/internal/pkg/loud.go"
CLAUDE_PROJECT_DIR=$module run "$hooks/format-go.sh" "$(json tool_input.file_path="$module/internal/pkg/loud.go")"
expect "reports lint findings as additionalContext" contains "$(context <<<"$out")" "fmt.Println\` forbidden"
expect "does not block on findings" test "$rc" -eq 0
CLAUDE_PROJECT_DIR=$root run "$hooks/format-go.sh" "$(json tool_input.file_path="$root/README.md")"
expect "ignores non-Go files" test "$rc" -eq 0 -a -z "$out"
rm "$module/internal/pkg/loud.go"

echo "# stop-gate.sh"
run "$hooks/stop-gate.sh" "$(json stop_hook_active=true)"
expect "does not loop when already continuing" test "$rc" -eq 0 -a -z "$err"
cp "$root/Makefile" "$module/"
git -C "$module" init -q
printf 'package pkg\n\nfunc Broken() int {\n\treturn "x"\n}\n' >"$module/internal/pkg/broken.go"
CLAUDE_PROJECT_DIR=$module run "$hooks/stop-gate.sh" "$(json stop_hook_active=false)"
expect "blocks stopping while make quick fails" test "$rc" -eq 2
expect "says what failed" contains "$err" "Quality gate failed"
rm "$module/internal/pkg/broken.go"
CLAUDE_PROJECT_DIR=$module run "$hooks/stop-gate.sh" "$(json stop_hook_active=false)"
expect "lets Claude stop when make quick passes" test "$rc" -eq 0

echo "# push-nudge.sh (advisory, smoke test)"
run "$hooks/push-nudge.sh" "$(json tool_input.command="git push" \
	tool_response.stderr=$'To github.com:o/r.git\n   abc1234..def5678  main -> main\n')"
expect "nudges after a push that updated a ref" contains "$(context <<<"$out")" "make sonar"

echo "# lsp-nudge.mjs (advisory, smoke test)"
node=$(command -v node || ls -d "$HOME"/.nvm/versions/node/*/bin/node 2>/dev/null | tail -n 1)
if [[ -z $node ]]; then
	echo "skip - node not found, lsp-nudge.mjs not tested"
else
	echo '{"type":"text","text":"no tool calls yet"}' >"$tmp/session.jsonl"
	run "$node" "$(json hook_event_name=PostToolUse tool_input.file_path=a.go transcript_path="$tmp/session.jsonl")" \
		"$hooks/lsp-nudge.mjs"
	expect "nudges after a Go edit without LSP call" contains "$(context <<<"$out")" "has not called the LSP"
fi

if (( failures > 0 )); then
	echo "$failures hook test(s) failed" >&2
	exit 1
fi
echo "All hook tests passed."
