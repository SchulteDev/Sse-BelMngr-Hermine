# shellcheck shell=bash
# Shared helpers for the Claude Code hooks in this directory (sourced, not executed).

# The tools from `make tools`; GOTOOLCHAIN=auto picks the Go from go.mod.
PATH="$PATH:$(go env GOPATH)/bin"

# hook_input reads the hook payload (JSON) from stdin into $HOOK_INPUT.
hook_input() {
	HOOK_INPUT=$(cat)
}

# json_get PATH prints a field of $HOOK_INPUT, e.g. json_get .tool_input.command; empty if absent.
# Uses python3 (jq is not available everywhere); returns 1 if python3 is missing.
json_get() {
	local path=$1
	if ! command -v python3 >/dev/null 2>&1; then
		echo "hook: python3 not found, cannot read the hook payload" >&2
		return 1
	fi
	python3 -c '
import json, sys
value = json.loads(sys.stdin.read() or "{}")
for key in sys.argv[1].lstrip(".").split("."):
    value = value.get(key) if isinstance(value, dict) else None
if isinstance(value, bool):
    value = str(value).lower()
print("" if value is None else value)
' "$path" <<<"$HOOK_INPUT"
}

# emit_context EVENT TEXT prints TEXT as additionalContext for Claude (hookSpecificOutput JSON).
emit_context() {
	local event=$1 text=$2
	python3 -c '
import json, sys
print(json.dumps({"hookSpecificOutput": {"hookEventName": sys.argv[1], "additionalContext": sys.argv[2]}}))
' "$event" "$text"
}
