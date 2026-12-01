#!/usr/bin/env bash
# Fails if a tracked text file contains a personal home directory (/home/... or C:\Users\...);
# maintainer paths leak easily from tool output into docs and tests. Allowed placeholders:
# /home/max/, /home/runner/ and C:\Users\<you>\.
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"
# -o prints every match as file:line:match, so each match is judged alone.
if git grep -noIE -e '/home/[A-Za-z0-9._-]+/' -e '[A-Za-z]:\\+Users\\+[^\\/" ]+\\' -- . |
	grep -vE ':(/home/(max|runner)/|[A-Za-z]:\\+Users\\+<you>\\)$' >&2; then
	echo "Personal paths found (above); use a placeholder (/home/max/, C:\\Users\\<you>\\) instead." >&2
	exit 1
fi
echo "No personal paths in tracked files."
