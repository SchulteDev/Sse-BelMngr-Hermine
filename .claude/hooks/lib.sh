# Shared helpers for the Claude Code hooks in this directory (sourced, not executed).

# Go toolchain from go.mod and installed tools (golangci-lint, gremlins, ...).
export PATH="$PATH:$HOME/go/bin"
for toolchain in "$HOME"/go/pkg/mod/golang.org/toolchain@*/bin; do
	[ -d "$toolchain" ] && PATH="$toolchain:$PATH"
done
unset toolchain

# hook_input reads the hook payload (JSON) from stdin into $HOOK_INPUT.
hook_input() {
	HOOK_INPUT=$(cat)
}

# json_get PATH prints a field of $HOOK_INPUT, e.g. json_get .tool_input.command; empty if absent.
# Uses jq, falling back to python3 where jq is not installed.
json_get() {
	if command -v jq >/dev/null 2>&1; then
		jq -r "$1 // empty" <<<"$HOOK_INPUT"
	elif command -v python3 >/dev/null 2>&1; then
		python3 -c '
import json, sys
value = json.loads(sys.stdin.read() or "{}")
for key in sys.argv[1].lstrip(".").split("."):
    value = value.get(key) if isinstance(value, dict) else None
if isinstance(value, bool):
    value = str(value).lower()
print("" if value is None else value)
' "$1" <<<"$HOOK_INPUT"
	else
		echo "hook: neither jq nor python3 found, cannot read the hook payload" >&2
		return 1
	fi
}
