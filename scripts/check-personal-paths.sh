#!/usr/bin/env bash
# Fails if a tracked text file contains a personal home directory (/home/... or C:\Users\...);
# maintainer paths leak easily from tool output into docs and tests.
# Allowed placeholders: /home/max/, /home/runner/ and C:\Users\<you>\.
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"

unix='/home/[A-Za-z0-9._-]+/'
windows='[A-Za-z]:\\+Users\\+[^\\/" ]+\\'
allowed='^(/home/(max|runner)/|[A-Za-z]:\\+Users\\+<you>\\)$'

# -o prints every match on its own line as file:line:match, so each match is judged alone.
hits=$(git grep -noIE -e "$unix" -e "$windows" -- . || true)
bad=$(printf '%s\n' "$hits" | ALLOWED="$allowed" awk 'NF {
	match_ = $0; sub(/^[^:]*:[0-9]+:/, "", match_)
	if (match_ !~ ENVIRON["ALLOWED"]) print
}')

if [ -n "$bad" ]; then
	echo "Personal paths found; use a placeholder (/home/max/, C:\\Users\\<you>\\) instead:" >&2
	printf '%s\n' "$bad" >&2
	exit 1
fi
echo "No personal paths in tracked files."
