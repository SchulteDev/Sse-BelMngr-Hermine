#!/usr/bin/env bash
# Pipe tests for the Claude Code hooks in .claude/hooks: feeds each hook a payload on stdin and
# checks exit code and output. Needs bash, python3, go and golangci-lint; the LSP nudge cases
# also need node and are skipped without it.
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
contains() { [[ $1 == *"$2"* ]]; }

echo "# guard-bash.sh"
data_dir=BelegManager-Daten
blocked=(
	"ls ~/Dokumente/$data_dir"
	"go run ."
	"go run . --concurrency 2 invoice.pdf"
	"go run -tags dev ./main.go invoice.pdf"
	"FOO=1 timeout 30 go run github.com/SchulteDev/Sse-BelMngr-Hermine invoice.pdf"
	"make build && ./Sse-BelMngr-Hermine invoice.pdf"
	"bin/Sse-BelMngr-Hermine_windows_amd64.exe invoice.pdf"
)
for cmd in "${blocked[@]}"; do
	run "$hooks/guard-bash.sh" "$(json tool_input.command="$cmd")"
	expect "blocks: $cmd" test "$rc" -eq 2
done
allowed=(
	"go run . --help"
	"go run . --beleg-manager-data-directory=/tmp/copy invoice.pdf"
	"go run . --beleg-manager-data-directory /tmp/copy invoice.pdf"
	"go test ./..."
	"git commit -m 'go run . without flags is blocked'"
	"grep -rn 'Sse-BelMngr-Hermine' README.md"
	$'cat <<EOF\ngo run .\nEOF'
)
for cmd in "${allowed[@]}"; do
	run "$hooks/guard-bash.sh" "$(json tool_input.command="$cmd")"
	expect "allows: ${cmd//$'\n'/ }" test "$rc" -eq 0
done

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

echo "# push-nudge.sh"
updated=$'To github.com:o/r.git\n   abc1234..def5678  main -> main\n'
run "$hooks/push-nudge.sh" "$(json tool_input.command="git push" tool_response.stderr="$updated")"
expect "nudges after a push that updated a ref" contains "$(context <<<"$out")" "make sonar"
run "$hooks/push-nudge.sh" "$(json tool_input.command="git -C ../r push -u origin feat/x" \
	tool_response.stdout=$' * [new branch]      feat/x -> feat/x\n')"
expect "nudges after pushing a new branch" contains "$(context <<<"$out")" "make sonar"
for cmd in "git push --dry-run" "git push -n" "git -C push-tools log" "git status"; do
	run "$hooks/push-nudge.sh" "$(json tool_input.command="$cmd" tool_response.stderr="$updated")"
	expect "quiet: $cmd" test "$rc" -eq 0 -a -z "$out"
done
run "$hooks/push-nudge.sh" "$(json tool_input.command="git push" tool_response.stderr="Everything up-to-date")"
expect "quiet when nothing was pushed" test "$rc" -eq 0 -a -z "$out"

echo "# lsp-nudge.mjs"
lsp_command=$(python3 -c '
import json, sys
print(json.load(open(sys.argv[1]))["hooks"]["SessionStart"][0]["hooks"][0]["command"])
' "$root/.claude/settings.json")
mkdir -p "$tmp/empty"
out=$(printf '{}' | CLAUDE_PROJECT_DIR=$root PATH=$tmp/empty /bin/bash -c "$lsp_command" 2>&1)
rc=$?
err=
expect "settings command is silent without node" test "$rc" -eq 0 -a -z "$out"

node=$(command -v node || ls -d "$HOME"/.nvm/versions/node/*/bin/node 2>/dev/null | tail -n 1)
if [ -z "$node" ]; then
	echo "skip - node not found, lsp-nudge.mjs not tested"
else
	nudge() { "$node" "$hooks/lsp-nudge.mjs" "$@"; }
	transcript=$tmp/session.jsonl
	echo '{"name":"LSP"} deferred listing only' >"$transcript"
	run nudge "$(json hook_event_name=SessionStart)" go
	expect "reminds at session start" contains "$(context <<<"$out")" "Go repo"
	run nudge "$(json hook_event_name=PostToolUse tool_input.file_path=a.go transcript_path="$transcript")" go
	expect "nudges after a Go edit without LSP call" contains "$(context <<<"$out")" "has not called the LSP"
	run nudge "$(json hook_event_name=PostToolUse tool_input.file_path=README.md transcript_path="$transcript")" go
	expect "quiet after a non-Go edit" test -z "$out"
	echo '{"type":"tool_use","id":"toolu_1","name":"LSP"}' >>"$transcript"
	run nudge "$(json hook_event_name=PostToolUse tool_input.file_path=a.go transcript_path="$transcript")" go
	expect "quiet once LSP was called" test -z "$out"
	run nudge "$(json hook_event_name=SubagentStart agent_id=a1)" go
	expect "briefs subagents" contains "$(context <<<"$out")" "confirm with Grep"
	# A subagent's transcript sits in <session>/subagents/ next to the main one.
	mkdir -p "$tmp/session/subagents"
	echo '{"type":"text","text":"no tool calls yet"}' >"$tmp/session/subagents/agent-a1.jsonl"
	run nudge "$(json hook_event_name=PostToolUse tool_input.file_path=a.go transcript_path="$transcript" agent_id=a1)" go
	expect "counts only a subagent's own LSP calls" contains "$(context <<<"$out")" "has not called the LSP"
	run nudge "$(json hook_event_name=SessionStart)" cobol
	expect "quiet for an unknown language" test "$rc" -eq 0 -a -z "$out"
fi

echo "# settings.json"
missing=$(python3 -c '
import json, os, re, sys
settings = json.load(open(sys.argv[1]))
for groups in settings["hooks"].values():
    for group in groups:
        for hook in group["hooks"]:
            for path in re.findall(r"\$CLAUDE_PROJECT_DIR\"?(/\S+?)(?=[\"\s]|$)", hook["command"]):
                if not os.path.isfile(sys.argv[2] + path):
                    print(path)
' "$root/.claude/settings.json" "$root")
rc=0 out=$missing err=
expect "every hook script exists" test -z "$missing"

if [ "$failures" -gt 0 ]; then
	echo "$failures hook test(s) failed" >&2
	exit 1
fi
echo "All hook tests passed."
